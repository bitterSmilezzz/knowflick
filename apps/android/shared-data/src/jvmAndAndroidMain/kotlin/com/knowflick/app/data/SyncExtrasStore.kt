package com.knowflick.app.data

import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionType
import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject

/**
 * 桌面同步 v2 扩展实体的只读缓存（D-01 学习/信息流界面第一步）。
 *
 * Android 当前只把笔记落进权威库；题目、学习目标、信息流收藏、产物、碎片、转写等实体
 * 由桌面同步推送后，在这里保留一份用于只读查看。只存最新修订（同 kind+id 高修订覆盖低修订），
 * 文件损坏返回失败而不是当成空列表。
 */
class SyncExtrasStore(private val baseDir: File) : SyncExtrasSink {

    data class Item(
        val kind: String,
        val id: String,
        val revision: Long,
        val title: String,
        val summary: String,
        val updatedAt: Long,
        val rawJson: String,
    )

    private val file: File get() = File(baseDir, FILE_NAME)

    @Synchronized
    override fun load(): Result<List<Item>> {
        if (!file.exists()) return Result.success(emptyList())
        return try {
            val root = Json.parseToJsonElement(file.readText()) as? JsonObject
                ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            val array = root["items"] as? JsonArray ?: JsonArray(emptyList())
            val items = ArrayList<Item>(array.size)
            for (element in array) {
                val obj = element as? JsonObject
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val kind = text(obj, "kind") ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val id = text(obj, "id") ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                items.add(
                    Item(
                        kind = kind,
                        id = id,
                        revision = text(obj, "revision")?.toLongOrNull() ?: 0L,
                        title = text(obj, "title") ?: "",
                        summary = text(obj, "summary") ?: "",
                        updatedAt = text(obj, "updatedAt")?.toLongOrNull() ?: 0L,
                        rawJson = text(obj, "rawJson") ?: "",
                    ),
                )
            }
            Result.success(items)
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    @Synchronized
    fun save(items: List<Item>): Result<Unit> {
        val payload = buildJsonObject {
            put("version", JsonPrimitive(FILE_VERSION))
            put("items", buildJsonArray {
                for (item in items) {
                    add(buildJsonObject {
                        put("kind", JsonPrimitive(item.kind))
                        put("id", JsonPrimitive(item.id))
                        put("revision", JsonPrimitive(item.revision))
                        put("title", JsonPrimitive(item.title))
                        put("summary", JsonPrimitive(item.summary))
                        put("updatedAt", JsonPrimitive(item.updatedAt))
                        put("rawJson", JsonPrimitive(item.rawJson))
                    })
                }
            })
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            if (AtomicFiles.replace(temp, file)) {
                Result.success(Unit)
            } else {
                Result.failure(IllegalStateException(WRITE_MESSAGE))
            }
        } catch (_: Exception) {
            temp.delete()
            Result.failure(IllegalStateException(WRITE_MESSAGE))
        }
    }

    /** 写入/更新一条扩展实体；低修订不覆盖高修订。返回更新后的列表。 */
    @Synchronized
    override fun upsert(kind: String, id: String, rawJson: String, revision: Long, updatedAt: Long): Result<List<Item>> {
        val current = load().getOrElse { return Result.failure(it) }
        val existing = current.firstOrNull { it.kind == kind && it.id == id }
        if (existing != null && existing.revision > revision) {
            return Result.success(current)
        }
        val display = describe(kind, rawJson)
        val updated = current.filterNot { it.kind == kind && it.id == id } + Item(
            kind = kind,
            id = id,
            revision = revision,
            title = display.first,
            summary = display.second,
            updatedAt = updatedAt,
            rawJson = rawJson,
        )
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated)
    }

    private fun text(obj: JsonObject, key: String): String? =
        (obj[key] as? JsonPrimitive)?.content

    companion object {
        /** 提取可安全打开的 http(s) 链接（信息流收藏 / 笔记碎片）；其它类型或无链接返回 null。 */
        fun toOpenUrl(item: Item): String? {
            if (item.kind != KIND_FEED_SAVED && item.kind != KIND_NOTE_FRAGMENT) return null
            val obj = runCatching { Json.parseToJsonElement(item.rawJson) as? JsonObject }.getOrNull() ?: return null
            val raw = when (item.kind) {
                KIND_FEED_SAVED -> (obj["url"] as? JsonPrimitive)?.content
                else -> (obj["sourceUrl"] as? JsonPrimitive)?.content
            }?.trim().orEmpty()
            if (raw.isEmpty()) return null
            val url = runCatching { java.net.URI(raw) }.getOrNull() ?: return null
            val scheme = url.scheme?.lowercase() ?: return null
            if (scheme != "http" && scheme != "https") return null
            if (url.host.isNullOrBlank()) return null
            return raw
        }

        /** 把同步缓存里的题目 payload 解析成可本地判分的 PracticeQuestion；非题目或字段无效返回 null。 */
        fun toPracticeQuestion(item: Item): PracticeQuestion? {
            if (item.kind != KIND_QUESTION) return null
            val obj = runCatching { Json.parseToJsonElement(item.rawJson) as? JsonObject }.getOrNull() ?: return null
            val type = QuestionType.entries.firstOrNull { it.wire == ((obj["type"] as? JsonPrimitive)?.content ?: "") } ?: return null
            val stem = (obj["stem"] as? JsonPrimitive)?.content?.trim().orEmpty()
            if (stem.isEmpty()) return null
            val options = ArrayList<String>()
            (obj["options"] as? JsonArray)?.forEach { element ->
                val opt = element as? JsonObject ?: return@forEach
                val key = (opt["key"] as? JsonPrimitive)?.content ?: ""
                val text = (opt["text"] as? JsonPrimitive)?.content ?: ""
                if (text.isNotBlank()) options.add(if (key.isBlank()) text else "$key. $text")
            }
            val answerObj = obj["answer"] as? JsonObject
            val keys = (answerObj?.get("keys") as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.content }.orEmpty()
            val bool = (answerObj?.get("bool") as? JsonPrimitive)?.booleanOrNull
            val reference = (answerObj?.get("reference") as? JsonPrimitive)?.content ?: ""
            return PracticeQuestion(
                id = item.id,
                type = type,
                stem = stem,
                options = options,
                answer = PracticeAnswer(keys = keys, bool = bool, reference = reference),
            )
        }

        /** 本地笔记草稿：由一条同步内容派生，id 稳定，重复保存不会多出一篇。 */
        data class NoteDraft(
            val id: String,
            val title: String,
            val bodyMd: String,
        )

        /** 可保存为本地笔记的同步内容类型（题目走练习，不落成笔记）。 */
        private val noteKinds = setOf(
            KIND_FEED_SAVED, KIND_NOTE_FRAGMENT, KIND_ARTIFACT, KIND_TRANSCRIPT,
        )

        /**
         * 把一条同步内容转成本地笔记草稿；不支持的类型返回 null。
         *
         * id 带 `sync-note-<kind>-` 前缀且由实体 kind+id 派生：重复点「保存为笔记」得到同一篇，
         * 不会每次多出一份；也不能与桌面自己推下来的笔记撞 id。
         */
        fun toNoteDraft(item: Item): NoteDraft? {
            if (item.kind !in noteKinds) return null
            val obj = runCatching { Json.parseToJsonElement(item.rawJson) as? JsonObject }.getOrNull() ?: return null
            fun text(key: String): String = (obj[key] as? JsonPrimitive)?.content?.trim().orEmpty()
            val title: String
            val body: String
            when (item.kind) {
                KIND_FEED_SAVED -> {
                    title = text("title").ifBlank { "收藏条目" }
                    body = buildString {
                        text("summary").takeIf { it.isNotBlank() }?.let { append(it).append("\n\n") }
                        val source = listOf(text("sourceTitle"), text("author")).filter { it.isNotBlank() }.joinToString(" · ")
                        if (source.isNotBlank()) append("来源：").append(source).append("\n")
                        text("url").takeIf { it.isNotBlank() }?.let { append("链接：").append(it).append("\n") }
                    }.trim()
                }
                KIND_NOTE_FRAGMENT -> {
                    title = "碎片 · " + (text("site").ifBlank { text("author").ifBlank { "笔记碎片" } })
                    body = buildString {
                        text("intent").takeIf { it.isNotBlank() }?.let { append("意图：").append(it).append("\n") }
                        text("sourceUrl").takeIf { it.isNotBlank() }?.let { append("链接：").append(it).append("\n") }
                        text("author").takeIf { it.isNotBlank() }?.let { append("作者：").append(it).append("\n") }
                    }.trim()
                }
                KIND_ARTIFACT -> {
                    title = text("title").ifBlank { "产物" }
                    body = text("contentMarkdown").ifBlank { detailText(KIND_ARTIFACT, item.rawJson) }
                }
                else -> {
                    val noteId = text("noteId").ifBlank { "笔记" }
                    title = "转写 · $noteId"
                    body = detailText(KIND_TRANSCRIPT, item.rawJson)
                }
            }
            return NoteDraft(
                id = "sync-note-" + item.kind + "-" + item.id,
                title = title,
                bodyMd = body.ifBlank { title },
            )
        }

        /**
         * 把同步缓存里的作答 payload 解析成本机作答记录；非作答、缺题目标识或作答时间无效时返回 null。
         *
         * 远端 id 形如 `android-<设备>-<题目>-<作答时间>`，本地题库 id 需要调用方按来源还原
         * （本机推上去的用设备前缀映射回来，桌面自己的直接用远端 id）。
         */
        fun toPracticeAttempt(item: Item): PracticeStore.Attempt? {
            if (item.kind != KIND_ATTEMPT) return null
            val obj = runCatching { Json.parseToJsonElement(item.rawJson) as? JsonObject }.getOrNull() ?: return null
            val questionId = (obj["questionId"] as? JsonPrimitive)?.content?.trim().orEmpty()
            if (questionId.isEmpty()) return null
            val answeredAt = (obj["createdAt"] as? JsonPrimitive)?.content?.toLongOrNull()
                ?: (obj["startedAt"] as? JsonPrimitive)?.content?.toLongOrNull()
                ?: return null
            if (answeredAt <= 0L) return null
            return PracticeStore.Attempt(
                questionId = questionId,
                responseJson = (obj["responseJson"] as? JsonPrimitive)?.content ?: "",
                correct = (obj["correct"] as? JsonPrimitive)?.content?.toBoolean() ?: false,
                selfScore = null,
                answeredAt = answeredAt,
            )
        }

        private fun field(rawJson: String, key: String): String {
            val obj = runCatching { Json.parseToJsonElement(rawJson) as? JsonObject }.getOrNull() ?: return ""
            return (obj[key] as? JsonPrimitive)?.content ?: ""
        }

        private fun preview(value: String, limit: Int = 120): String {
        val single = value.replace(Regex("\\s+"), " ").trim()
        return if (single.length > limit) single.take(limit) + "…" else single
    }

        fun describe(kind: String, rawJson: String): Pair<String, String> = when (kind) {
        KIND_QUESTION -> {
            val stem = field(rawJson, "stem").ifBlank { "题目" }
            val type = field(rawJson, "type")
            val explanation = field(rawJson, "explanation")
            stem to preview(listOf(typeLabel(type), explanation).filter { it.isNotBlank() }.joinToString(" · "))
        }
        KIND_FEED_SAVED -> {
            val title = field(rawJson, "title").ifBlank { "收藏条目" }
            val source = field(rawJson, "sourceTitle")
            val summary = field(rawJson, "summary").ifBlank { field(rawJson, "url") }
            title to preview(listOf(source, summary).filter { it.isNotBlank() }.joinToString(" · "))
        }
        KIND_LEARNING_GOAL -> {
            val name = field(rawJson, "examName").ifBlank { "学习目标" }
            val target = field(rawJson, "target").ifBlank { field(rawJson, "syllabusSource") }
            name to preview(target)
        }
        KIND_ARTIFACT -> {
            val title = field(rawJson, "title").ifBlank { "产物" }
            val type = field(rawJson, "artifactType")
            val content = field(rawJson, "contentMarkdown")
            title to preview(listOf(type, content).filter { it.isNotBlank() }.joinToString(" · "))
        }
        KIND_NOTE_FRAGMENT -> {
            val site = field(rawJson, "site").ifBlank { "笔记碎片" }
            site to preview(field(rawJson, "sourceUrl").ifBlank { field(rawJson, "intent") })
        }
        KIND_ATTEMPT -> {
            val questionId = field(rawJson, "questionId").ifBlank { "题目" }
            val correct = field(rawJson, "correct") == "true"
            "作答 · $questionId" to preview(if (correct) "答对" else "答错")
        }
        KIND_TRANSCRIPT -> {
            val noteId = field(rawJson, "noteId").ifBlank { "笔记" }
            val obj = runCatching { Json.parseToJsonElement(rawJson) as? JsonObject }.getOrNull()
            val segments = (obj?.get("segments") as? JsonArray)?.size ?: 0
            val runs = (obj?.get("runs") as? JsonArray)?.size ?: 0
            "转写 · $noteId" to "$runs 个版本 · $segments 段"
        }
        else -> "扩展内容" to ""
    }

        private fun typeLabel(type: String): String = when (type) {
        "single" -> "单选题"
        "multi" -> "多选题"
        "judge" -> "判断题"
        "case" -> "主观题"
        else -> type
    }

    /** 展开详情文本（只读展示用）：按实体类型从 payload 中提取有用字段。 */
    fun detailText(kind: String, rawJson: String): String {
        val obj = runCatching { Json.parseToJsonElement(rawJson) as? JsonObject }.getOrNull()
            ?: return "内容无法解析"
        fun text(key: String): String = (obj[key] as? JsonPrimitive)?.content ?: ""
        return when (kind) {
            KIND_QUESTION -> {
                val lines = ArrayList<String>()
                val options = obj["options"] as? JsonArray
                if (options != null) {
                    for (item in options) {
                        val option = item as? JsonObject ?: continue
                        val key = (option["key"] as? JsonPrimitive)?.content ?: ""
                        val label = (option["text"] as? JsonPrimitive)?.content ?: ""
                        if (label.isNotBlank()) lines.add("$key. $label")
                    }
                }
                val answer = obj["answer"] as? JsonObject
                if (answer != null) {
                    val keys = (answer["keys"] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.content }.orEmpty()
                    val bool = (answer["bool"] as? JsonPrimitive)?.content
                    val reference = (answer["reference"] as? JsonPrimitive)?.content ?: ""
                    val rendered = when {
                        keys.isNotEmpty() -> keys.joinToString(", ")
                        bool != null -> if (bool == "true") "对" else "错"
                        reference.isNotBlank() -> reference
                        else -> ""
                    }
                    if (rendered.isNotBlank()) lines.add("答案：$rendered")
                }
                val explanation = text("explanation")
                if (explanation.isNotBlank()) lines.add("解析：$explanation")
                lines.joinToString("\n").ifBlank { text("stem") }
            }
            KIND_FEED_SAVED -> {
                val lines = ArrayList<String>()
                text("summary").takeIf { it.isNotBlank() }?.let { lines.add(it) }
                val source = listOf(text("sourceTitle"), text("author")).filter { it.isNotBlank() }.joinToString(" · ")
                if (source.isNotBlank()) lines.add("来源：$source")
                text("url").takeIf { it.isNotBlank() }?.let { lines.add("链接：$it") }
                lines.joinToString("\n")
            }
            KIND_LEARNING_GOAL -> {
                val lines = ArrayList<String>()
                text("target").takeIf { it.isNotBlank() }?.let { lines.add("目标：$it") }
                val subjects = (obj["subjects"] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.content }.orEmpty()
                if (subjects.isNotEmpty()) lines.add("科目：${subjects.joinToString("、")}")
                text("syllabusSource").takeIf { it.isNotBlank() }?.let { lines.add("大纲来源：$it") }
                lines.joinToString("\n")
            }
            KIND_ARTIFACT -> text("contentMarkdown").ifBlank { text("title") }
            KIND_ATTEMPT -> {
                val lines = ArrayList<String>()
                lines.add(if (text("correct") == "true") "结果：答对" else "结果：答错")
                text("questionId").takeIf { it.isNotBlank() }?.let { lines.add("题目：$it") }
                text("responseJson").takeIf { it.isNotBlank() }?.let { lines.add("作答：$it") }
                text("mode").takeIf { it.isNotBlank() }?.let { lines.add("模式：$it") }
                lines.joinToString("\n")
            }
            KIND_NOTE_FRAGMENT -> listOf(
                text("sourceUrl").takeIf { it.isNotBlank() }?.let { "链接：$it" } ?: "",
                text("intent").takeIf { it.isNotBlank() }?.let { "意图：$it" } ?: "",
                text("author").takeIf { it.isNotBlank() }?.let { "作者：$it" } ?: "",
            ).filter { it.isNotBlank() }.joinToString("\n")
            KIND_TRANSCRIPT -> {
                val runs = obj["runs"] as? JsonArray ?: JsonArray(emptyList())
                val segments = obj["segments"] as? JsonArray ?: JsonArray(emptyList())
                val lines = ArrayList<String>()
                lines.add("${runs.size} 个版本 · ${segments.size} 段")
                for (item in segments.take(20)) {
                    val seg = item as? JsonObject ?: continue
                    val start = ((seg["startMs"] as? JsonPrimitive)?.content ?: "0").toLongOrNull() ?: 0L
                    val text = (seg["text"] as? JsonPrimitive)?.content ?: ""
                    if (text.isNotBlank()) lines.add("[${formatStamp(start)}] $text")
                }
                if (segments.size > 20) lines.add("…… 还有 ${segments.size - 20} 段，完整内容在桌面端查看")
                lines.joinToString("\n")
            }
            else -> ""
        }
    }

    private fun formatStamp(ms: Long): String {
        val total = (ms / 1000).coerceAtLeast(0L)
        return "%02d:%02d".format(total / 60, total % 60)
    }


        const val FILE_NAME = "sync-extras.json"
        const val FILE_VERSION = 1
        const val CORRUPT_MESSAGE = "同步扩展内容缓存损坏；请重新同步以刷新。"
        const val WRITE_MESSAGE = "同步扩展内容缓存写入失败；本次内容可能没有保存。"

        const val KIND_QUESTION = "question"
        const val KIND_FEED_SAVED = "feedsaved"
        const val KIND_LEARNING_GOAL = "learning_goal"
        const val KIND_ARTIFACT = "artifact"
        const val KIND_NOTE_FRAGMENT = "note_fragment"
        const val KIND_TRANSCRIPT = "transcript"
        const val KIND_ATTEMPT = "question_attempt"

        private val supported = setOf(
            KIND_QUESTION, KIND_FEED_SAVED, KIND_LEARNING_GOAL,
            KIND_ARTIFACT, KIND_NOTE_FRAGMENT, KIND_TRANSCRIPT, KIND_ATTEMPT,
        )

        fun isSupported(kind: String): Boolean = kind in supported

        fun kindLabel(kind: String): String = when (kind) {
            KIND_QUESTION -> "题目"
            KIND_FEED_SAVED -> "信息流收藏"
            KIND_LEARNING_GOAL -> "学习目标"
            KIND_ARTIFACT -> "产物"
            KIND_NOTE_FRAGMENT -> "笔记碎片"
            KIND_TRANSCRIPT -> "转写"
            KIND_ATTEMPT -> "作答记录"
            else -> kind
        }
    }
}
