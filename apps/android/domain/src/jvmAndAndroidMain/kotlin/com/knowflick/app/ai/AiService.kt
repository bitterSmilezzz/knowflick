package com.knowflick.app.ai

import com.knowflick.app.domain.CardSource
import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.net.executeCancellable
import java.net.URL
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.add
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

/**
 * OpenAI 兼容 Chat Completions 客户端（移植自 macOS AIService）：
 * - endpoint 拼接口径一致：保留服务商自定义前缀，仅裸域名补 /v1
 * - 流式生成 + 增量对象扫描，够数即停；429/5xx 指数退避重试
 * - 近重复抑制（归一化标题 + bigram Jaccard）与 ≥80 字门槛；超 6 张自动分批
 */
class AiService internal constructor(
    private val client: OkHttpClient,
    private val retryBaseDelayMs: Long = 1_000L,
    private val versionName: String = "development",
) {
    /**
     * 宿主用的公开构造器：**刻意不暴露 `OkHttpClient`**。
     * 否则 OkHttp 就得从 `:domain` 的 implementation 提升为 api，让每个消费者都被迫把网络库
     * 挂在类路径上（`:shared-ui`、`:shared-data` 都不需要它）；而暴露出来的公开签名也会把
     * 实现细节钉进各端。需要自定义客户端（重试、超时）的场景在测试里用 internal 构造器。
     */
    constructor(versionName: String = "development") : this(defaultClient(), 1_000L, versionName)

    private val jsonMedia = "application/json; charset=utf-8".toMediaTypeOrNull()!!

    suspend fun ping(settings: AiSettings, apiKey: String) {
        val key = apiKey.trim()
        val needsKey = requiresKey(settings.baseURL)
        if (needsKey && key.isEmpty()) throw AiError.MissingKey()
        val body = buildJsonObject {
            // 连通性探测专用的兜底模型：设置页允许只填 Base URL + Key 就测连接，
            // 此时发一个最小请求（max_tokens=1）即可判定端点可用。
            // 生成路径不使用兜底（见 generateCards 的 model 校验），避免静默改用户所选模型。
            put("model", settings.model.ifBlank { PROBE_MODEL })
            put("messages", buildJsonArray {
                add(buildJsonObject { put("role", "user"); put("content", "ping") })
            })
            put("max_tokens", 1)
            put("stream", false)
        }
        val request = Request.Builder()
            .url(completionURL(settings.baseURL))
            .post(body.toString().toRequestBody(jsonMedia))
            .header("Content-Type", "application/json")
            .header("User-Agent", userAgent())
            .apply { if (needsKey && key.isNotEmpty()) header("Authorization", "Bearer $key") }
            .build()
        client.executeCancellable(request) { response ->
            if (!response.isSuccessful) {
                throw AiError.HttpStatus(response.code, errorMessage(response.body?.string().orEmpty()))
            }
        }
    }

    /**
     * 会议录音转写（OpenAI 兼容 `/audio/transcriptions`，仅发往用户自配端点）。
     *
     * 返回服务端 JSON 的 `text` 字段（去首尾空白）；响应缺字段或为空时明确报错，不返回空串冒充成功。
     */
    suspend fun transcribeAudio(
        settings: AiSettings,
        apiKey: String,
        fileName: String,
        audio: ByteArray,
        model: String = DEFAULT_TRANSCRIPTION_MODEL,
    ): String {
        val key = apiKey.trim()
        val needsKey = requiresKey(settings.baseURL)
        if (needsKey && key.isEmpty()) throw AiError.MissingKey()
        if (settings.baseURL.isBlank()) throw AiError.BadRequest("baseURL 为空")
        if (audio.isEmpty()) throw AiError.BadRequest("录音内容为空")
        if (model.isBlank()) throw AiError.BadRequest("转写模型为空")
        val safeName = fileName.substringAfterLast('/').substringAfterLast('\\').ifBlank { "recording.m4a" }
        val mediaType = when (safeName.substringAfterLast('.', "").lowercase()) {
            "mp3" -> "audio/mpeg"
            "wav" -> "audio/wav"
            "m4a", "mp4" -> "audio/mp4"
            "ogg", "opus" -> "audio/ogg"
            "webm" -> "audio/webm"
            else -> "application/octet-stream"
        }.toMediaTypeOrNull()
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("file", safeName, audio.toRequestBody(mediaType))
            .addFormDataPart("model", model)
            .addFormDataPart("response_format", "json")
            .build()
        val request = Request.Builder()
            .url(transcriptionURL(settings.baseURL))
            .post(body)
            .header("User-Agent", userAgent())
            .apply { if (needsKey && key.isNotEmpty()) header("Authorization", "Bearer $key") }
            .build()
        return client.executeCancellable(request) { response ->
            if (!response.isSuccessful) {
                throw AiError.HttpStatus(response.code, errorMessage(response.body?.string().orEmpty()))
            }
            val raw = response.body?.string().orEmpty()
            val text = runCatching {
                val obj = Json.parseToJsonElement(raw).jsonObjectSafe()
                obj["text"]?.primitiveContent()
            }.getOrNull()?.trim()
                ?: throw AiError.Parse("转写响应缺少 text 字段")
            if (text.isEmpty()) throw AiError.Parse("转写结果为空")
            text
        }
    }

    /**
     * 生成知识卡片。
     *
     * @param onDelta 增量文本回调，**在 OkHttp 回调线程（非主线程）执行**，UI 侧若直接写
     *   Compose 状态必须先切回主线程；另注意 429/5xx 重试会重放整段流，回调可能收到重复增量。
     * 上限 20；单请求 ≤6 张自动分批。
     */
    suspend fun generateCards(
        settings: AiSettings,
        apiKey: String,
        count: Int,
        excludeHeadlines: List<String>,
        topic: String? = null,
        preferredSources: List<String> = emptyList(),
        onDelta: ((String) -> Unit)? = null,
    ): List<KnowledgeCard> {
        val key = apiKey.trim()
        val needsKey = requiresKey(settings.baseURL)
        if (needsKey && key.isEmpty()) throw AiError.MissingKey()
        if (settings.baseURL.isBlank()) throw AiError.BadRequest("baseURL 为空")
        // 与 ping 的探测兜底口径统一：生成路径**不接受**空模型。此前这里会原样发出
        // `"model": ""`（服务商侧 400），而 ping 却兜底 gpt-4o-mini，两处行为不一致。
        // UI 侧由 AiSettings.isConfigured 前置拦截，这里失败快速并给出可读原因。
        if (settings.model.isBlank()) throw AiError.BadRequest("模型为空，请先在设置里选择或填写模型")
        if (count !in 1..20) throw AiError.BadRequest("生成数量须为 1–20")

        val seenHeadlines = excludeHeadlines.map { AiTextUtils.normalizeHeadline(it) }.toMutableSet()
        val excludedBigrams = excludeHeadlines.map { AiTextUtils.bigramSet(it) }.toMutableList()
        // 分批时保留「最近 100 条」而非「前 100 条」：服务端排除名单是聊天补全的上下文，
        // 用 take(100) 会让第 2..4 批看不到前一批新排除的标题，把「预防重复」降级成「事后过滤」。
        val excludeList = excludeHeadlines.takeLast(EXCLUDE_HEADLINE_LIMIT).toMutableList()
        val allCards = ArrayList<KnowledgeCard>(count)
        val now = System.currentTimeMillis()

        val batches = ArrayList<Int>()
        var remaining = count
        while (remaining > 0) {
            val batch = minOf(remaining, MAX_CARDS_PER_REQUEST)
            batches.add(batch)
            remaining -= batch
        }

        val allPayloads: List<AiCardPayload> = if (batches.size == 1) {
            requestBatch(
                settings, key, needsKey, batches[0], topic,
                excludeList.takeLast(EXCLUDE_HEADLINE_LIMIT), onDelta,
            )
        } else {
            coroutineScope {
                batches.map { batch ->
                    async {
                        requestBatch(
                            settings, key, needsKey, batch, topic,
                            excludeList.takeLast(EXCLUDE_HEADLINE_LIMIT), onDelta,
                        )
                    }
                }.awaitAll().flatten()
            }
        }

        for (payload in allPayloads) {
            if (payload.details.length < 80) continue
            val headlineKey = AiTextUtils.normalizeHeadline(payload.headline)
            val bigram = AiTextUtils.bigramSet(payload.headline)
            if (headlineKey.isEmpty() || !seenHeadlines.add(headlineKey)) continue
            if (excludedBigrams.any { AiTextUtils.jaccard(bigram, it) > AiTextUtils.NEAR_DUPLICATE_THRESHOLD }) continue
            seenHeadlines += headlineKey
            excludedBigrams += bigram
            excludeList += payload.headline
            allCards += KnowledgeCard(
                id = newId(),
                category = com.knowflick.app.domain.CategoryRegistry.normalize(payload.category, custom = emptyList()),
                headline = payload.headline,
                summary = payload.summary,
                details = payload.details,
                links = AiTextUtils.buildSearchLinks(
                    keywords = payload.searchKeywords,
                    preferred = preferredSources,
                    aiSources = payload.sources,
                ),
                source = CardSource.AI,
                createdAt = now,
            )
            if (allCards.size >= count) break
        }
        if (allCards.isEmpty()) throw AiError.NoUsableCards()
        return allCards
    }

    private suspend fun requestBatch(
        settings: AiSettings,
        apiKey: String,
        needsKey: Boolean,
        batchCount: Int,
        topic: String?,
        excludeList: List<String>,
        onDelta: ((String) -> Unit)?,
    ): List<AiCardPayload> {
        val body = buildJsonObject {
            put("model", settings.model)
            put("messages", buildJsonArray {
                add(buildJsonObject {
                    put("role", "system")
                    put("content", AiTextUtils.cardSystemPrompt(
                        categoryWhitelist = com.knowflick.app.domain.CategoryRegistry.BUILTIN_CATEGORY,
                        sourcesHint = "维基百科、国家地理、NASA 等权威科普站点",
                    ))
                })
                add(buildJsonObject {
                    put("role", "user")
                    put("content", AiTextUtils.cardUserPrompt(batchCount, topic, excludeList, categoryFilter = ""))
                })
            })
            put("temperature", 0.8)
            put("max_tokens", minOf(8192, maxOf(1200, batchCount * 900 + 400)))
            put("stream", true)
        }
        val request = Request.Builder()
            .url(completionURL(settings.baseURL))
            .post(body.toString().toRequestBody(jsonMedia))
            .header("Content-Type", "application/json")
            .header("User-Agent", userAgent())
            .apply { if (needsKey && apiKey.isNotEmpty()) header("Authorization", "Bearer $apiKey") }
            .build()

        return executeForPayloads(request, wanted = batchCount, onDelta = onDelta)
    }

    /**
     * 把外部材料（网页剪藏 / 粘贴的长笔记）提炼成卡片。移植自 macOS
     * `AIService.transformNoteToCards`，提示词与 mac 逐字一致（见 [AiTextUtils.transformPrompt]）。
     *
     * 与 [generateCards] 的差别：不注入分类白名单、不排除历史标题（提炼要忠于原文而不是创作），
     * 但保留「详情 ≥80 字」质量门槛；网页来源由调用方结合剪藏摘要统一归因。
     */
    suspend fun transformNoteToCards(
        settings: AiSettings,
        apiKey: String,
        note: String,
    ): List<KnowledgeCard> {
        val trimmed = note.trim()
        if (trimmed.isEmpty()) return emptyList()
        val key = apiKey.trim()
        val needsKey = requiresKey(settings.baseURL)
        if (needsKey && key.isEmpty()) throw AiError.MissingKey()
        if (settings.baseURL.isBlank()) throw AiError.BadRequest("baseURL 为空")
        if (settings.model.isBlank()) throw AiError.BadRequest("模型为空，请先在设置里选择或填写模型")

        val body = buildJsonObject {
            put("model", settings.model)
            put("messages", buildJsonArray {
                add(buildJsonObject {
                    put("role", "system")
                    put(
                        "content",
                        "你是一位博学敏锐的知识架构师。你的任务是将用户提供的非结构化笔记、长文或书摘，" +
                            "提炼提纯为 1 到 5 张结构精炼、具有深刻洞察力的 KnowFlick 知识卡片，必须且仅输出标准 JSON 数组。"
                    )
                })
                add(buildJsonObject {
                    put("role", "user")
                    put("content", AiTextUtils.transformPrompt(trimmed))
                })
            })
            put("temperature", 0.7)
            put("max_tokens", 3200)
            put("stream", true)
        }
        val request = Request.Builder()
            .url(completionURL(settings.baseURL))
            .post(body.toString().toRequestBody(jsonMedia))
            .header("Content-Type", "application/json")
            .header("User-Agent", userAgent())
            .apply { if (needsKey && key.isNotEmpty()) header("Authorization", "Bearer $key") }
            .build()

        val payloads = executeForPayloads(request, wanted = MAX_TRANSFORM_CARDS, onDelta = null)
        val now = System.currentTimeMillis()
        val seen = HashSet<String>()
        val cards = ArrayList<KnowledgeCard>(payloads.size)
        for (payload in payloads) {
            if (payload.details.length < 80) continue
            val headlineKey = AiTextUtils.normalizeHeadline(payload.headline)
            if (headlineKey.isEmpty() || !seen.add(headlineKey)) continue
            val links = AiTextUtils.buildSearchLinks(
                keywords = payload.searchKeywords,
                preferred = emptyList(),
                aiSources = payload.sources,
            )
            cards += KnowledgeCard(
                id = newId(),
                category = com.knowflick.app.domain.CategoryRegistry.normalize(payload.category, custom = emptyList()),
                headline = payload.headline,
                summary = payload.summary,
                details = payload.details,
                links = links,
                source = CardSource.IMPORTED,
                createdAt = now,
            )
        }
        if (cards.isEmpty()) throw AiError.NoUsableCards()
        return cards
    }

    /** 发一次流式请求并收够 `wanted` 个完整 JSON 对象；429/5xx 指数退避重试 */
    private suspend fun executeForPayloads(
        request: Request,
        wanted: Int,
        onDelta: ((String) -> Unit)?,
    ): List<AiCardPayload> {
        for (attempt in 0 until 3) {
            try {
                return client.executeCancellable(request) { response ->
                    if (!response.isSuccessful) throw AiError.HttpStatus(response.code, errorMessage(response.body?.string().orEmpty()))
                    val source = response.body?.source() ?: throw AiError.Network("无响应体")
                    val scanner = AiObjectScanner()
                    while (true) {
                        val line = source.readUtf8Line() ?: break
                        if (line.trim() == "data: [DONE]") break
                        val delta = sseContentDelta(line)
                        if (delta.isNullOrEmpty()) continue
                        scanner.append(delta)
                        onDelta?.invoke(delta)
                        if (scanner.objects.size >= wanted) break
                    }
                    val found = scanner.objects
                    if (found.isEmpty()) throw AiError.Parse("AI 未返回可用回复，请重试")
                    found
                }
            } catch (e: AiError.HttpStatus) {
                if ((e.code == 429 || e.code in 500..599) && attempt < 2) {
                    kotlinx.coroutines.delay(retryBaseDelayMs * (1L shl attempt))
                    continue
                }
                throw e
            }
        }
        throw AiError.Network("重试耗尽")
    }

    /**
     * 卡片深度追问流式对话（移植自 macOS AIService.streamCardChat）：
     * - 导师人设 System Prompt（注入当前卡片领域、标题、摘要、深度解析段落与权威链接）
     * - 截取历史记录最近 10 条（保上下文聚焦并省 token）
     * - SSE 逐行读取 delta 并通过 onDelta 回调，支持协程取消
     * - 429/5xx 指数退避重试（一旦产出过内容则不重放，避免用户看到拼接重复内容）
     *
     * @param onDelta 增量文本回调，在 OkHttp 回调线程执行
     */
    suspend fun streamCardChat(
        card: KnowledgeCard,
        history: List<CardChatMessage>,
        userPrompt: String,
        settings: AiSettings,
        apiKey: String,
        onDelta: (String) -> Unit,
    ) {
        val key = apiKey.trim()
        val needsKey = requiresKey(settings.baseURL)
        if (needsKey && key.isEmpty()) throw AiError.MissingKey()
        if (settings.baseURL.isBlank()) throw AiError.BadRequest("baseURL 为空")
        if (settings.model.isBlank()) throw AiError.BadRequest("模型为空，请先在设置里选择或填写模型")

        val systemPrompt = buildCardChatSystemPrompt(card)

        val messagesArray = buildJsonArray {
            add(buildJsonObject {
                put("role", "system")
                put("content", systemPrompt)
            })
            val recent = history.takeLast(10)
            for (msg in recent) {
                when (msg.sender) {
                    MessageSender.USER -> add(buildJsonObject {
                        put("role", "user")
                        put("content", msg.content)
                    })
                    MessageSender.ASSISTANT -> add(buildJsonObject {
                        put("role", "assistant")
                        put("content", msg.content)
                    })
                    MessageSender.SYSTEM -> {}
                }
            }
            add(buildJsonObject {
                put("role", "user")
                put("content", userPrompt)
            })
        }

        val body = buildJsonObject {
            put("model", settings.model)
            put("messages", messagesArray)
            put("temperature", 0.7)
            put("max_tokens", 2048)
            put("stream", true)
        }

        val request = Request.Builder()
            .url(completionURL(settings.baseURL))
            .post(body.toString().toRequestBody(jsonMedia))
            .header("Content-Type", "application/json")
            .header("User-Agent", userAgent())
            .apply { if (needsKey && key.isNotEmpty()) header("Authorization", "Bearer $key") }
            .build()

        var hasYielded = false
        for (attempt in 0 until 3) {
            try {
                client.executeCancellable(request) { response ->
                    if (!response.isSuccessful) {
                        throw AiError.HttpStatus(response.code, errorMessage(response.body?.string().orEmpty()))
                    }
                    val source = response.body?.source() ?: throw AiError.Network("无响应体")
                    while (true) {
                        val line = source.readUtf8Line() ?: break
                        if (line.trim() == "data: [DONE]") break
                        val delta = sseContentDelta(line)
                        if (!delta.isNullOrEmpty()) {
                            hasYielded = true
                            onDelta(delta)
                        }
                    }
                }
                if (!hasYielded) throw AiError.Parse("AI 未返回可用回复，请重试")
                return
            } catch (e: AiError.HttpStatus) {
                if ((e.code == 429 || e.code in 500..599) && !hasYielded && attempt < 2) {
                    kotlinx.coroutines.delay(retryBaseDelayMs * (1L shl attempt))
                    continue
                }
                throw e
            }
        }
        throw AiError.Network("重试耗尽")
    }

    companion object {
        fun buildCardChatSystemPrompt(card: KnowledgeCard): String {
            val sourcesPart = if (card.links.isNotEmpty()) {
                "\n- 权威来源偏好：" + card.links.joinToString("、") { it.title }
            } else ""
            return """
                你是一位兼具渊博学识、通透洞察与亲和力的 AI 知识导师（AI Learning Companion）。
                当前读者正在精读一张精选知识卡片，需要你针对该卡片提供更深层次的探究、机制拆解、现实案例比喻或关联启发。

                【当前卡片上下文】
                - 领域分类：${card.category}
                - 核心观点：${card.headline}
                - 内容摘要：${card.summary}
                - 深度解析：
                ${card.paragraphs.joinToString("\n")}$sourcesPart

                【导师回复原则】
                1. 针对性与准确性：紧密围绕卡片内容与用户的追问展开，不讲假大空的套话，用清晰生动的逻辑讲透“为什么”与底层机理。
                2. 通俗与形象：善于使用生动的现实比喻、思想实验或工业界实战案例降低认知门槛，但保持学术严谨。
                3. 排版美感：使用优美的 Markdown 排版（适度加粗重点、使用要点列表、代码块注明语言），段落舒缓呼吸。
                4. 启发式延伸：在回答末尾，可简短抛出一个反直觉思考题或相关交叉学科延伸方向，引导读者继续探索。
            """.trimIndent()
        }

        private const val MAX_CARDS_PER_REQUEST = 6
        /** 提炼提示词让模型产出 1–5 张，收够 5 张就停流 */
        private const val MAX_TRANSFORM_CARDS = 5

        /** 排除标题随请求发送的条数上限（服务端上下文，单点决定） */
        private const val EXCLUDE_HEADLINE_LIMIT = 100

        /** 仅用于连通性探测的兜底模型（生成路径不使用） */
        private const val PROBE_MODEL = "gpt-4o-mini"

        /** 录音转写的默认模型（OpenAI 兼容端点）；调用方也可显式传其它模型名。 */
        const val DEFAULT_TRANSCRIPTION_MODEL = "whisper-1"

        /** 保留服务商自定义 API 前缀，只有裸域名才补 /v1（与 macOS 口径一致） */
        fun completionURL(baseURL: String): URL {
            val raw = baseURL.trim()
            val url = runCatching { URL(raw) }.getOrNull()
                ?: throw AiError.BadRequest("请输入有效的 HTTP(S) API Base URL")
            if (url.protocol !in listOf("https", "http")) throw AiError.BadRequest("请输入有效的 HTTP(S) API Base URL")
            var path = url.path ?: ""
            while (path.endsWith("/")) path = path.dropLast(1)
            if (!path.endsWith("/chat/completions")) {
                path += if (path.isEmpty()) "/v1/chat/completions" else "/chat/completions"
            }
            return URL(url.protocol, url.host, url.port, path)
        }

        /** 转写接口 URL：保留服务商自定义前缀，裸域名补 /v1；容忍误填的 chat/completions 后缀。 */
        fun transcriptionURL(baseURL: String): URL {
            val raw = baseURL.trim()
            val url = runCatching { URL(raw) }.getOrNull()
                ?: throw AiError.BadRequest("请输入有效的 HTTP(S) API Base URL")
            if (url.protocol !in listOf("https", "http")) throw AiError.BadRequest("请输入有效的 HTTP(S) API Base URL")
            var path = url.path ?: ""
            while (path.endsWith("/")) path = path.dropLast(1)
            if (path.endsWith("/chat/completions")) path = path.removeSuffix("/chat/completions")
            if (!path.endsWith("/audio/transcriptions")) {
                path += if (path.isEmpty()) "/v1/audio/transcriptions" else "/audio/transcriptions"
            }
            return URL(url.protocol, url.host, url.port, path)
        }

        /** "data: {json}" → 内容增量（兼容 delta.content / message.content） */
        fun sseContentDelta(line: String): String? {
            val trimmed = line.trim()
            if (!trimmed.startsWith("data:")) return null
            val payload = trimmed.drop(5).trim()
            if (payload.isEmpty() || payload == "[DONE]") return null
            return runCatching {
                val obj = Json.parseToJsonElement(payload).jsonObjectSafe()
                val choices = obj["choices"] as? kotlinx.serialization.json.JsonArray ?: return null
                val first = choices.firstOrNull() as? kotlinx.serialization.json.JsonObject ?: return null
                val delta = first["delta"] as? kotlinx.serialization.json.JsonObject
                val message = first["message"] as? kotlinx.serialization.json.JsonObject
                delta?.get("content")?.primitiveContent()
                    ?: message?.get("content")?.primitiveContent()
            }.getOrNull()
        }

        /** 从错误响应体提取 message 字段（上限 600 字符） */
        fun errorMessage(body: String): String = runCatching {
            val obj = Json.parseToJsonElement(body).jsonObjectSafe()
            val error = obj["error"] as? kotlinx.serialization.json.JsonObject
            (error?.get("message") as? kotlinx.serialization.json.JsonPrimitive)?.content
                ?: (obj["message"] as? kotlinx.serialization.json.JsonPrimitive)?.content
        }.getOrNull() ?: body.take(600)

        /** 本地部署识别：回环主机或 Ollama 默认端口（与 macOS 表驱动口径一致） */
        fun requiresKey(baseURL: String): Boolean = !AiProviderPresets.match(baseURL).let { it.id in AiProviderPresets.keylessIds }

        private fun defaultClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(180, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            // 整体呼叫上限：流式响应只要持续吐字节就不会触发 readTimeout，
            // 没有 callTimeout 时卡住的流会让 isGenerating 永远为真。
            .callTimeout(300, TimeUnit.SECONDS)
            .build()

    }

    private fun userAgent(): String = "KnowFlick-Android/$versionName"
}

private fun newId(): String = java.util.UUID.randomUUID().toString().uppercase()

private fun kotlinx.serialization.json.JsonElement.jsonObjectSafe(): kotlinx.serialization.json.JsonObject =
    this as kotlinx.serialization.json.JsonObject

private fun kotlinx.serialization.json.JsonElement.primitiveContent(): String? =
    (this as? kotlinx.serialization.json.JsonPrimitive)?.content
