package com.knowflick.app.data

import java.security.MessageDigest
import java.util.Base64
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步分片协议（P3-5.3）的**安卓版**。
 *
 * 分片名 = `kind-<净化后的 id>-rN.<sha256(分片体字节)>`。
 * 内容寻址意味着**名字由内容决定**：两端算出的名字不同，就互相看不见对方的分片。
 * 所以字节级一致是硬要求，用桌面生成的黄金向量钉住（与判据同一套路）。
 *
 * 字段顺序、`base` 空时省略、`deletedAt` 显式 null、Go 的 HTML 字符转义——
 * 都要与桌面 `encoding/json` 一致。
 */
object SyncShardProtocol {

    /** 分片体。与桌面 `syncShardBody` 一一对应，顺序也一致。 */
    data class ShardBody(
        val kind: String,
        val id: String,
        val revision: Long,
        val deletedAt: Long?,
        val originDevice: String,
        val base: String,
        /** 实体内容（原始字节）。 */
        val payload: ByteArray,
    )

    /**
     * 编码分片体，**字节必须与桌面逐字节相同**。
     *
     * payload 是**嵌套 JSON 对象**而不是字符串——桌面那边是 json.RawMessage。
     * 注意：RawMessage 嵌进去时仍会**再做一次 HTML 转义**（`<` → `\u003c`），
     * 所以传进来的 payload 必须是已经按 Go 规则编码好的字节。
     * 手写拼接是为了控制字节：kotlinx 会重排或用不同转义，字节一变内容寻址的名字就变了。
     */
    fun encode(body: ShardBody): ByteArray {
        val out = StringBuilder()
        out.append("{")
        out.append("\"kind\":").append(goJsonString(body.kind))
        out.append(",\"id\":").append(goJsonString(body.id))
        out.append(",\"revision\":").append(body.revision)
        out.append(",\"deletedAt\":")
        if (body.deletedAt == null) out.append("null") else out.append(body.deletedAt)
        out.append(",\"originDevice\":").append(goJsonString(body.originDevice))
        if (body.base.isNotEmpty()) {
            out.append(",\"base\":").append(goJsonString(body.base))
        }
        out.append(",\"payload\":").append(String(body.payload, Charsets.UTF_8))
        out.append("}")
        return out.toString().toByteArray(Charsets.UTF_8)
    }

    /**
     * 与 Go `encoding/json` **同一套**字符串转义。
     *
     * 关键差异：Go 默认把 `<` `>` `&` 转成 \u003c \u003e \u0026（防 HTML 注入），
     * kotlinx 不会——两者混用会让含这些字符的标题算出**不同的分片名**，
     * 两端就互相看不见对方的分片。所以这里手写，不用 kotlinx 的编码。
     *
     * Go 还会转义 U+2028 / U+2029（JSON 里合法的行分隔符）。
     *
     * **转义要覆盖 payload 内部**：实测 `json.Marshal` 嵌 `json.RawMessage` 时
     * **也会**把里面的裸 `<` 转成 `\u003c`（除非显式 SetEscapeHTML(false)，本仓没用）。
     * 桌面链路的 payload 是 `json.Marshal(backupNote)` 的结果，**本身已转义**，
     * 所以看上去「原样嵌入」也对；但安卓若从**原始实体**构造 payload，
     * 就必须先按同一规则转义，否则分片名字会与桌面不同。
     */
    fun goJsonString(value: String): String {
        val out = StringBuilder(value.length + 2)
        out.append('\"') // 双引号
        for (r in value) {
            when (r.code) {
                34 -> out.append("\\\"")
                92 -> out.append("\\\\")
                10 -> out.append("\\n")
                13 -> out.append("\\r")
                9 -> out.append("\\t")
                60 -> out.append("\\u003c")
                62 -> out.append("\\u003e")
                38 -> out.append("\\u0026")
                0x2028 -> out.append("\\u2028")
                0x2029 -> out.append("\\u2029")
                else -> {
                    if (r.code < 0x20) {
                        out.append("\\u").append(String.format("%04x", r.code))
                    } else {
                        out.append(r)
                    }
                }
            }
        }
        out.append('\"')
        return out.toString()
    }

    /**
     * 分片名：`kind-<净化后的 id>-rN.<sha256(分片体字节)>`。
     *
     * 净化规则与桌面一致：只保留字母数字与 `-` `_`，其余换 `_`；
     * 超过 48 字符时截断并补 4 字节短哈希（防撞名）。
     */
    fun shardName(body: ShardBody, bytes: ByteArray = encode(body)): String {
        return shardName(body.kind, body.id, body.revision, bytes)
    }

    fun shardName(kind: String, id: String, revision: Long, bytes: ByteArray): String {
        return kind + "-" + sanitizeShardSegment(id) + "-r" + revision + "." + digest(bytes)
    }

    /** 净化 id：与桌面 sanitizeShardSegment 同一规则。 */
    fun sanitizeShardSegment(id: String): String {
        val max = 48
        val sb = StringBuilder()
        for (r in id) {
            val code = r.code
            val keep = (code in 97..122) || (code in 65..90) || (code in 48..57) || code == 45 || code == 95
            sb.append(if (keep) r else "_")
        }
        var out = sb.toString()
        if (out.length > max) {
            val sum = MessageDigest.getInstance("SHA-256").digest(id.toByteArray(Charsets.UTF_8))
            val suffix = sum.take(4).joinToString("") { "%02x".format(it) }
            out = out.substring(0, max) + "-" + suffix
        }
        return out
    }

    /** SHA-256 十六进制小写，与桌面 shardDigest 同一算法。 */
    fun digest(data: ByteArray): String {
        val sum = MessageDigest.getInstance("SHA-256").digest(data)
        val out = StringBuilder(sum.size * 2)
        for (b in sum) {
            val v = b.toInt() and 0xff
            out.append("0123456789abcdef"[v ushr 4])
            out.append("0123456789abcdef"[v and 0x0f])
        }
        return out.toString()
    }

    /**
     * 解析远端分片名：拿到 kind、id、修订号。解析不出来返回 null。
     *
     * 远端目录里可能有别的工具放的杂项文件，不该让同步整体失败。
     */
    fun parseShardName(name: String): Parsed? {
        val dot = name.indexOf('.')
        val stem: String
        val digestPart: String?
        if (dot >= 0) {
            stem = name.substring(0, dot)
            digestPart = name.substring(dot + 1)
            if (!isShardDigest(digestPart)) return null
        } else {
            stem = name
            digestPart = null
        }
        val marker = stem.lastIndexOf("-r")
        if (marker <= 0) return null
        val revision = stem.substring(marker + 2).toLongOrNull() ?: return null
        if (revision <= 0) return null
        val kindAndId = stem.substring(0, marker)
        val sep = kindAndId.indexOf('-')
        if (sep <= 0) return null
        val kind = kindAndId.substring(0, sep)
        val id = kindAndId.substring(sep + 1)
        if (kind.isEmpty() || id.isEmpty()) return null
        return Parsed(kind, id, revision, digestPart)
    }

    /** 解析结果。 */
    data class Parsed(val kind: String, val id: String, val revision: Long, val digest: String?)

    /** 摘要必须是 64 位十六进制。 */
    fun isShardDigest(text: String): Boolean {
        if (text.length != 64) return false
        return text.all { it in '0'..'9' || it in 'a'..'f' }
    }


    /**
     * 笔记实体（与桌面 backupNote 字段一一对应）。
     *
     * 为什么单独建模：分片体的 payload 是 `json.Marshal(backupNote)` 的结果，
     * 安卓要从**原始字段**编出同一串字节，才能自己产生可被桌面识别的分片。
     */
    data class NoteEntity(
        val id: String,
        val title: String,
        val bodyMd: String,
        val notebook: String? = null,
        val tags: List<String> = emptyList(),
        val isPinned: Boolean = false,
        val isFavorite: Boolean = false,
        val archivedAt: Long? = null,
        val sourceMaterialId: String? = null,
        val currentRevision: Long = 1,
        val createdAt: Long = 0,
        val updatedAt: Long = 0,
        val isDeleted: Boolean = false,
        val deletedAt: Long? = null,
        val excludeFromProfile: Boolean = false,
    )

    /**
     * 把笔记实体编成 payload 字节，**字段顺序与转义规则与桌面一致**。
     *
     * 顺序照 backupNote 的声明顺序：id, title, bodyMd, notebook, tags, isPinned,
     * isFavorite, archivedAt, sourceMaterialId, currentRevision, createdAt, updatedAt,
     * isDeleted, deletedAt, excludeFromProfile。
     */
    fun encodeNote(entity: NoteEntity): ByteArray {
        val out = StringBuilder()
        out.append("{")
        out.append("\"id\":").append(goJsonString(entity.id))
        out.append(",\"title\":").append(goJsonString(entity.title))
        out.append(",\"bodyMd\":").append(goJsonString(entity.bodyMd))
        out.append(",\"notebook\":").append(nullableString(entity.notebook))
        out.append(",\"tags\":[").append(entity.tags.joinToString(",") { goJsonString(it) }).append("]")
        out.append(",\"isPinned\":").append(entity.isPinned)
        out.append(",\"isFavorite\":").append(entity.isFavorite)
        out.append(",\"archivedAt\":").append(nullableNumber(entity.archivedAt))
        out.append(",\"sourceMaterialId\":").append(nullableString(entity.sourceMaterialId))
        out.append(",\"currentRevision\":").append(entity.currentRevision)
        out.append(",\"createdAt\":").append(entity.createdAt)
        out.append(",\"updatedAt\":").append(entity.updatedAt)
        out.append(",\"isDeleted\":").append(entity.isDeleted)
        out.append(",\"deletedAt\":").append(nullableNumber(entity.deletedAt))
        out.append(",\"excludeFromProfile\":").append(entity.excludeFromProfile)
        out.append("}")
        return out.toString().toByteArray(Charsets.UTF_8)
    }

    /**
     * 题目实体（与桌面 `syncedQuestion` 字段一一对应）。
     *
     * 选项按桌面的 `{key,text}` 形状给；安卓练习页里的选项是整串文本，键由调用方按位置给。
     */
    data class QuestionEntity(
        val id: String,
        val type: String,
        val stem: String,
        val options: List<Pair<String, String>> = emptyList(),
        val answerKeys: List<String> = emptyList(),
        val answerBool: Boolean? = null,
        val answerReference: String = "",
        val explanation: String = "",
        val difficulty: Int = 0,
        val nodeIds: List<String> = emptyList(),
        val sourceKind: String = "user",
        val sourceRef: String = "",
        val verified: Boolean = false,
        val createdAt: Long = 0,
        val updatedAt: Long = 0,
    )

    /**
     * 把题目实体编成 payload 字节，**字段顺序与转义规则与桌面一致**。
     *
     * 顺序照 `syncedQuestion` 的声明顺序：id, type, stem, options, answer, explanation,
     * difficulty, nodeIds, sourceKind, sourceRef, verified, createdAt, updatedAt。
     * answer 的三个字段都带 omitempty：空键列表、null 布尔、空参考答案都不写出来。
     */
    fun encodeQuestion(entity: QuestionEntity): ByteArray {
        val out = StringBuilder()
        out.append("{")
        out.append("\"id\":").append(goJsonString(entity.id))
        out.append(",\"type\":").append(goJsonString(entity.type))
        out.append(",\"stem\":").append(goJsonString(entity.stem))
        out.append(",\"options\":[")
        out.append(entity.options.joinToString(",") { (key, text) ->
            "{\"key\":" + goJsonString(key) + ",\"text\":" + goJsonString(text) + "}"
        })
        out.append("]")
        out.append(",\"answer\":{")
        val answerParts = mutableListOf<String>()
        if (entity.answerKeys.isNotEmpty()) {
            answerParts.add("\"keys\":[" + entity.answerKeys.joinToString(",") { goJsonString(it) } + "]")
        }
        entity.answerBool?.let { answerParts.add("\"bool\":" + it) }
        if (entity.answerReference.isNotEmpty()) {
            answerParts.add("\"reference\":" + goJsonString(entity.answerReference))
        }
        out.append(answerParts.joinToString(","))
        out.append("}")
        out.append(",\"explanation\":").append(goJsonString(entity.explanation))
        out.append(",\"difficulty\":").append(entity.difficulty)
        out.append(",\"nodeIds\":[").append(entity.nodeIds.joinToString(",") { goJsonString(it) }).append("]")
        out.append(",\"sourceKind\":").append(goJsonString(entity.sourceKind))
        out.append(",\"sourceRef\":").append(goJsonString(entity.sourceRef))
        out.append(",\"verified\":").append(entity.verified)
        out.append(",\"createdAt\":").append(entity.createdAt)
        out.append(",\"updatedAt\":").append(entity.updatedAt)
        out.append("}")
        return out.toString().toByteArray(Charsets.UTF_8)
    }

    /**
     * 作答事件实体（与桌面 `syncedAttempt` 字段一一对应）。
     *
     * 作答是**不可变事件**：id 必须由内容稳定派生（设备 + 题目 + 作答时间），
     * 这样重复推送算出同一个分片名，远端不会多出一份。
     */
    data class AttemptEntity(
        val id: String,
        val questionId: String,
        val mode: String,
        val startedAt: Long,
        val durationMs: Long,
        val responseJson: String,
        val correct: Boolean,
        val createdAt: Long,
    )

    /** 作答 payload：顺序照 `syncedAttempt` 的声明顺序。 */
    fun encodeAttempt(entity: AttemptEntity): ByteArray {
        val out = StringBuilder()
        out.append("{")
        out.append("\"id\":").append(goJsonString(entity.id))
        out.append(",\"questionId\":").append(goJsonString(entity.questionId))
        out.append(",\"mode\":").append(goJsonString(entity.mode))
        out.append(",\"startedAt\":").append(entity.startedAt)
        out.append(",\"durationMs\":").append(entity.durationMs)
        out.append(",\"responseJson\":").append(goJsonString(entity.responseJson))
        out.append(",\"correct\":").append(entity.correct)
        out.append(",\"createdAt\":").append(entity.createdAt)
        out.append("}")
        return out.toString().toByteArray(Charsets.UTF_8)
    }

    private fun nullableString(value: String?): String =
        if (value == null) "null" else goJsonString(value)

    private fun nullableNumber(value: Long?): String = if (value == null) "null" else value.toString()

    /**
     * 从分片体真实字节里切出 payload 的**原始子串**。
     *
     * 为什么不能用 JSON 解析再拼回去：kotlinx 的解析会**丢掉原始键序**，
     * 而 payload 是嵌套进分片体的对象，键序一变字节就变、分片名就变。
     */
    fun extractPayloadBytes(bytes: ByteArray): ByteArray {
        val text = String(bytes, Charsets.UTF_8)
        val marker = "\"payload\":"
        val start = text.indexOf(marker)
        if (start < 0) return ByteArray(0)
        val from = start + marker.length
        var depth = 0
        var inString = false
        var escaped = false
        var i = from
        while (i < text.length) {
            val c = text[i]
            if (inString) {
                when {
                    escaped -> escaped = false
                    c == '\\' -> escaped = true
                    c == '\"' -> inString = false
                }
            } else {
                when (c) {
                    '\"' -> inString = true
                    '{', '[' -> depth++
                    '}', ']' -> {
                        depth--
                        if (depth == 0) return text.substring(from, i + 1).toByteArray(Charsets.UTF_8)
                    }
                }
            }
            i++
        }
        return ByteArray(0)
    }

    /** 从夹具里解析分片向量。 */
    fun parseShardVectors(json: String): List<ShardVector> {
        val root = Json.parseToJsonElement(json).jsonObject
        val list = (root["shards"] as? JsonArray) ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            val body = obj["body"]!!.jsonObject
            val bytes = Base64.getDecoder().decode(obj["bytes"]!!.jsonPrimitive.content)
            ShardVector(
                name = obj["name"]!!.jsonPrimitive.content,
                bytes = bytes,
                shardName = obj["shardName"]!!.jsonPrimitive.content,
                body = ShardBody(
                    kind = body["kind"]!!.jsonPrimitive.content,
                    id = body["id"]!!.jsonPrimitive.content,
                    revision = body["revision"]!!.jsonPrimitive.content.toLong(),
                    deletedAt = body["deletedAt"].longOrNull(),
                    originDevice = body["originDevice"]!!.jsonPrimitive.content,
                    base = body["base"]?.jsonPrimitive?.content ?: "",
                    payload = extractPayloadBytes(bytes),
                ),
            )
        }
    }

    /** 一条实体级向量：给原始字段，核对安卓能否编出同一串 payload 字节。 */
    data class NoteVector(
        val name: String,
        val entity: NoteEntity,
        val expectedPayload: ByteArray,
    )

    /** 解析实体级向量。 */
    fun parseNoteVectors(json: String): List<NoteVector> {
        val root = Json.parseToJsonElement(json).jsonObject
        val list = (root["notes"] as? JsonArray) ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            val tags = (obj["tags"] as? JsonArray)?.map { it.jsonPrimitive.content } ?: emptyList()
            NoteVector(
                name = obj["name"]!!.jsonPrimitive.content,
                entity = NoteEntity(
                    id = obj["id"]!!.jsonPrimitive.content,
                    title = obj["title"]!!.jsonPrimitive.content,
                    bodyMd = obj["bodyMd"]!!.jsonPrimitive.content,
                    // 这三个字段参与内容寻址（分片名由 payload 字节决定），
                    // 读不进来就等于这条向量测不到它们的编码。
                    notebook = obj["notebook"].stringOrNull(),
                    tags = tags,
                    isPinned = obj["isPinned"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                    isFavorite = obj["isFavorite"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                    archivedAt = obj["archivedAt"].longOrNull(),
                    sourceMaterialId = obj["sourceMaterialId"].stringOrNull(),
                    currentRevision = obj["currentRevision"]!!.jsonPrimitive.content.toLong(),
                    createdAt = obj["createdAt"]?.jsonPrimitive?.content?.toLong() ?: 0,
                    updatedAt = obj["updatedAt"]?.jsonPrimitive?.content?.toLong() ?: 0,
                    // 删除态也进 payload 字节：墓碑向量缺了这两项就测不到删除的编码。
                    isDeleted = obj["isDeleted"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                    deletedAt = obj["deletedAt"].longOrNull(),
                ),
                expectedPayload = Base64.getDecoder().decode(obj["expectedPayload"]!!.jsonPrimitive.content),
            )
        }
    }

    /** 一条题目实体级向量：给原始字段，核对安卓能否编出同一串 payload 字节。 */
    data class QuestionVector(
        val name: String,
        val entity: QuestionEntity,
        val expectedPayload: ByteArray,
    )

    /** 解析题目实体级向量。 */
    fun parseQuestionVectors(json: String): List<QuestionVector> {
        val root = Json.parseToJsonElement(json).jsonObject
        val list = (root["questions"] as? JsonArray) ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            val options = (obj["options"] as? JsonArray)?.map { option ->
                val item = option.jsonObject
                (item["key"]?.jsonPrimitive?.content ?: "") to (item["text"]?.jsonPrimitive?.content ?: "")
            } ?: emptyList()
            val answer = obj["answer"]?.jsonObject
            QuestionVector(
                name = obj["name"]!!.jsonPrimitive.content,
                entity = QuestionEntity(
                    id = obj["id"]!!.jsonPrimitive.content,
                    type = obj["type"]!!.jsonPrimitive.content,
                    stem = obj["stem"]!!.jsonPrimitive.content,
                    options = options,
                    answerKeys = (answer?.get("keys") as? JsonArray)?.map { it.jsonPrimitive.content } ?: emptyList(),
                    answerBool = answer?.get("bool")?.jsonPrimitive?.content?.toBoolean(),
                    answerReference = answer?.get("reference")?.jsonPrimitive?.content ?: "",
                    explanation = obj["explanation"]?.jsonPrimitive?.content ?: "",
                    difficulty = obj["difficulty"]?.jsonPrimitive?.content?.toInt() ?: 0,
                    nodeIds = (obj["nodeIds"] as? JsonArray)?.map { it.jsonPrimitive.content } ?: emptyList(),
                    sourceKind = obj["sourceKind"]?.jsonPrimitive?.content ?: "",
                    sourceRef = obj["sourceRef"]?.jsonPrimitive?.content ?: "",
                    verified = obj["verified"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                    createdAt = obj["createdAt"]?.jsonPrimitive?.content?.toLong() ?: 0,
                    updatedAt = obj["updatedAt"]?.jsonPrimitive?.content?.toLong() ?: 0,
                ),
                expectedPayload = Base64.getDecoder().decode(obj["expectedPayload"]!!.jsonPrimitive.content),
            )
        }
    }

    /** 一条作答实体级向量：给原始字段，核对安卓能否编出同一串 payload 字节。 */
    data class AttemptVector(
        val name: String,
        val entity: AttemptEntity,
        val expectedPayload: ByteArray,
    )

    /** 解析作答实体级向量。 */
    fun parseAttemptVectors(json: String): List<AttemptVector> {
        val root = Json.parseToJsonElement(json).jsonObject
        val list = (root["attempts"] as? JsonArray) ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            AttemptVector(
                name = obj["name"]!!.jsonPrimitive.content,
                entity = AttemptEntity(
                    id = obj["id"]!!.jsonPrimitive.content,
                    questionId = obj["questionId"]!!.jsonPrimitive.content,
                    mode = obj["mode"]!!.jsonPrimitive.content,
                    startedAt = obj["startedAt"]!!.jsonPrimitive.content.toLong(),
                    durationMs = obj["durationMs"]!!.jsonPrimitive.content.toLong(),
                    responseJson = obj["responseJson"]!!.jsonPrimitive.content,
                    correct = obj["correct"]!!.jsonPrimitive.content.toBoolean(),
                    createdAt = obj["createdAt"]!!.jsonPrimitive.content.toLong(),
                ),
                expectedPayload = Base64.getDecoder().decode(obj["expectedPayload"]!!.jsonPrimitive.content),
            )
        }
    }

    /** 一条分片协议向量。 */
    data class ShardVector(
        val name: String,
        val bytes: ByteArray,
        val shardName: String,
        val body: ShardBody,
    )

    private fun JsonElement?.longOrNull(): Long? {
        if (this == null || this.toString() == "null") return null
        return this.jsonPrimitive.content.toLong()
    }

    /**
     * 读可为空的字符串字段（JSON null 传回 null）。
     *
     * 不能直接用 jsonPrimitive.content：JsonNull 也是 JsonPrimitive，
     * 它的 content 是字面量 "null"，会被当成一个叫 "null" 的笔记本名写进 payload，
     * 于是分片名与桌面不同。
     */
    private fun JsonElement?.stringOrNull(): String? {
        if (this == null || this.toString() == "null") return null
        return this.jsonPrimitive.content
    }
}