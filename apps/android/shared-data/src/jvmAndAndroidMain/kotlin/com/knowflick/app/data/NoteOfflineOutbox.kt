package com.knowflick.app.data

import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray

/**
 * P3-5.3（过渡）：在同步通道未就绪前，记录离线时保存过的笔记 id，
 * 提醒用户通过「导出给桌面」回传；导出成功后清空。
 *
 * 不做自动与桌面合并——那才是 P3-1 同步引擎的职责。
 *
 * 失败**不静默**：写盘失败与文件损坏都返回错误，界面照实提示。
 * 若把它们都当成「0 篇待回传」，用户会以为改动已经回传完毕——
 * 这正是 [NoteStorage] 那条「损坏只报错不写入」的同一口径。
 */
class NoteOfflineOutbox(private val baseDir: File) : NoteOutboxSink {

    init {
        baseDir.mkdirs()
    }

    private val file get() = File(baseDir, FILE_NAME)

    /** 读失败（损坏、无权限）时返回错误；空集合只代表「确实没有待回传」。 */
    @Synchronized
    override fun pendingIds(): Result<List<String>> {
        if (!file.exists()) return Result.success(emptyList())
        return try {
            val parsed = Json.parseToJsonElement(file.readText())
            val arr = parsed as? JsonArray
                ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            Result.success(
                arr.mapNotNull { el ->
                    val prim = el as? JsonPrimitive
                    if (prim != null && prim.isString) prim.content else null
                }.filter { it.isNotBlank() }.sorted(),
            )
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    /** 计数；读不出来时返回 -1，界面据此显示错误而不是「0」。 */
    @Synchronized
    override fun countOrError(): Int = pendingIds().fold(onSuccess = { it.size }, onFailure = { -1 })

    /** 标记一篇笔记待回传。返回是否真的落盘（写失败要让保存路径知道）。 */
    @Synchronized
    override fun markDirty(noteId: String): Boolean {
        if (noteId.isBlank()) return true
        val existing = pendingIds().getOrNull() ?: return false
        return writeIds(existing.toSet() + noteId)
    }

    @Synchronized
    override fun clear(): Boolean {
        if (!file.exists()) return true
        return file.delete()
    }

    private fun writeIds(ids: Set<String>): Boolean {
        if (ids.isEmpty()) return clear()
        val payload = buildJsonArray {
            ids.sorted().forEach { add(JsonPrimitive(it)) }
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            AtomicFiles.replace(temp, file)
        } catch (_: Exception) {
            temp.delete()
            false
        }
    }

    companion object {
        const val FILE_NAME = "note-offline-outbox.json"
        const val CORRUPT_MESSAGE = "待回传队列损坏，未做任何写入；请检查 `store/note-offline-outbox.json`。"
    }
}