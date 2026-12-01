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
 */
class NoteOfflineOutbox(private val baseDir: File) {

    init {
        baseDir.mkdirs()
    }

    private val file get() = File(baseDir, FILE_NAME)

    @Synchronized
    fun markDirty(noteId: String) {
        if (noteId.isBlank()) return
        val ids = readIds().toMutableSet()
        ids.add(noteId)
        writeIds(ids)
    }

    @Synchronized
    fun count(): Int = readIds().size

    @Synchronized
    fun pendingIds(): List<String> = readIds().sorted()

    @Synchronized
    fun clear() {
        if (file.exists()) file.delete()
    }

    private fun readIds(): Set<String> {
        if (!file.exists()) return emptySet()
        return try {
            val parsed = Json.parseToJsonElement(file.readText())
            val arr = parsed as? JsonArray ?: return emptySet()
            arr.mapNotNull { el ->
                val prim = el as? JsonPrimitive
                if (prim != null && prim.isString) prim.content else null
            }.filter { it.isNotBlank() }.toSet()
        } catch (_: Exception) {
            emptySet()
        }
    }

    private fun writeIds(ids: Set<String>) {
        if (ids.isEmpty()) {
            clear()
            return
        }
        val payload = buildJsonArray {
            ids.sorted().forEach { add(JsonPrimitive(it)) }
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        temp.writeText(payload.toString())
        temp.renameTo(file)
    }

    companion object {
        const val FILE_NAME = "note-offline-outbox.json"
    }
}