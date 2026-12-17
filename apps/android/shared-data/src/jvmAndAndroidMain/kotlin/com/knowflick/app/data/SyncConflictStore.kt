package com.knowflick.app.data

import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步冲突的本地副本（P3-5.3），对应桌面 `sync_conflicts` 表。
 *
 * 为什么必须落盘：判据说「记冲突」时**不应用**远端内容，
 * 只在计数里加一的话，那份远端内容就没人要了——
 * 表现为「同步说成功，但另一台的改动悄悄没了」，也就是规格里禁止的「静默选一边」。
 * 桌面把它落进 `sync_conflicts` 表并留给人处理；安卓这一层先把它留住，
 * 让人至少能在文件里看到两份内容各是什么。
 *
 * 一条实体只留一条未解决的冲突：旧那条指向的版本已被超越，
 * 既没法有意义地「采纳」，又会让用户反复处理同一件事（与桌面同一口径）。
 */
class SyncConflictStore(private val baseDir: File) : SyncConflictSink {

    init {
        baseDir.mkdirs()
    }

    /** 一条未解决的冲突。 */
    data class Conflict(
        val kind: String,
        val id: String,
        /** 本机这一版的 JSON（原始字节的文本形式）。 */
        val localJson: String,
        /** 远端这一版的 JSON。 */
        val remoteJson: String,
        val localRevision: Long,
        val remoteRevision: Long,
        val detectedAt: Long,
        /**
         * 两份内容的**可展示文本**，记录冲突时就算好。
         *
         * 为什么不让界面去解析 JSON：冲突里存的是原始分片字节，
         * 界面要显示标题与正文就得自己解 JSON——而手写提取器很容易在转义上出错
         *（引号、换行、HTML 字符），且没有测试能覆盖。
         * 记录时算好，界面只读字符串：解析留在有 kotlinx 的数据层，且可单测。
         */
        val localTitle: String = "",
        /** 本端正文首行预览；本端没有这篇时为空串。 */
        val localPreview: String = "",
        val remoteTitle: String = "",
        /** 远端正文全文（「按远端正文合并」要用它，不能用截断过的预览）。 */
        val remoteBody: String = "",
        /** 远端正文首行预览。 */
        val remotePreview: String = "",
    )

    private val file: File get() = File(baseDir, FILE_NAME)

    /** 读全部未解决的冲突；损坏返回失败而不是空表。 */
    override fun load(): Result<List<Conflict>> {
        if (!file.exists()) return Result.success(emptyList())
        return try {
            val root = Json.parseToJsonElement(file.readText())
            val list = root as? JsonArray ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            val items = mutableListOf<Conflict>()
            list.forEach { element ->
                val obj = element as? JsonObject ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                items += Conflict(
                    kind = obj["kind"]?.jsonPrimitive?.content ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE)),
                    id = obj["id"]?.jsonPrimitive?.content ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE)),
                    localJson = obj["localJson"]?.jsonPrimitive?.content ?: "",
                    remoteJson = obj["remoteJson"]?.jsonPrimitive?.content ?: "",
                    localRevision = obj["localRevision"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0,
                    remoteRevision = obj["remoteRevision"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0,
                    detectedAt = obj["detectedAt"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0,
                    localTitle = obj["localTitle"]?.jsonPrimitive?.content ?: "",
                    localPreview = obj["localPreview"]?.jsonPrimitive?.content ?: "",
                    remoteTitle = obj["remoteTitle"]?.jsonPrimitive?.content ?: "",
                    remoteBody = obj["remoteBody"]?.jsonPrimitive?.content ?: "",
                    remotePreview = obj["remotePreview"]?.jsonPrimitive?.content ?: "",
                )
            }
            Result.success(items)
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    /**
     * 记一条冲突（同一实体只留最新一条）。
     *
     * 写失败要报错：冲突没留住 = 远端那份内容丢了 = 静默选边。
     */
    @Synchronized
    override fun record(conflict: Conflict): Result<Unit> {
        val existing = load().getOrElse { return Result.failure(it) }
        val kept = existing.filter { !(it.kind == conflict.kind && it.id == conflict.id) } + conflict
        return write(kept)
    }

    /** 解决一条冲突（人工处理完）。 */
    @Synchronized
    override fun resolve(kind: String, id: String): Result<Unit> {
        val existing = load().getOrElse { return Result.failure(it) }
        return write(existing.filter { !(it.kind == kind && it.id == id) })
    }

    /** 未解决的冲突条数；读失败返回 -1，界面据此显示「读不出来」而不是「没有冲突」。 */
    fun countOrError(): Int {
        val loaded = load()
        return loaded.getOrElse { return -1 }.size
    }

    private fun write(items: List<Conflict>): Result<Unit> {
        val payload = buildJsonArray {
            items.forEach { conflict ->
                add(buildJsonObject {
                    put("kind", JsonPrimitive(conflict.kind))
                    put("id", JsonPrimitive(conflict.id))
                    put("localJson", JsonPrimitive(conflict.localJson))
                    put("remoteJson", JsonPrimitive(conflict.remoteJson))
                    put("localRevision", JsonPrimitive(conflict.localRevision))
                    put("remoteRevision", JsonPrimitive(conflict.remoteRevision))
                    put("detectedAt", JsonPrimitive(conflict.detectedAt))
                    put("localTitle", JsonPrimitive(conflict.localTitle))
                    put("localPreview", JsonPrimitive(conflict.localPreview))
                    put("remoteTitle", JsonPrimitive(conflict.remoteTitle))
                    put("remoteBody", JsonPrimitive(conflict.remoteBody))
                    put("remotePreview", JsonPrimitive(conflict.remotePreview))
                })
            }
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            if (!AtomicFiles.replace(temp, file)) {
                return Result.failure(IllegalStateException(WRITE_MESSAGE))
            }
            Result.success(Unit)
        } catch (_: Exception) {
            temp.delete()
            Result.failure(IllegalStateException(WRITE_MESSAGE))
        }
    }

    companion object {
        const val FILE_NAME = "sync-conflicts.json"

        /**
         * 正文预览：取首个非空行，最多 80 字。
         *
         * 为什么截断：冲突列表要能一眼看出「两边差在哪」，把整篇正文摊开既占地方又读不出重点。
         * 截断的位置固定在**行**边界，不能截在词中间——那会让人以为原文就是这样。
         */
        fun preview(bodyMd: String): String {
            val first = bodyMd.lineSequence().firstOrNull { it.isNotBlank() }?.trim() ?: ""
            if (first.isEmpty()) return ""
            return if (first.length > 80) first.take(80) + "…" else first
        }
        const val CORRUPT_MESSAGE = "同步冲突文件损坏，已停止读写；请检查 store/sync-conflicts.json。"
        const val WRITE_MESSAGE = "同步冲突写入失败；远端那份内容可能没留住。"
    }
}
