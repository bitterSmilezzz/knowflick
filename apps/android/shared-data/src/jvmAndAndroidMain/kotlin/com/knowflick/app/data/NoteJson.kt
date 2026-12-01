package com.knowflick.app.data

import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put

/**
 * 笔记的 JSON 编解码（P3-5.1 读入 / P3-5.2 本地存储共用一份）。
 *
 * 为什么抽出来：读桌面 `notes.json` 与读本机 `notes.local.json` 是**同一份结构**。
 * 两处各写一个解码器，字段默认值迟早会漂移——表现是「导入时能读，重启后打不开」
 * 这种只在特定字段缺失时才出现的怪故障。字段名与桌面 `src/domain/note.ts` 一致。
 *
 * 解码策略沿用 [NoteFileIO]：**逐条挽救**。缺 id / title 视为坏条目（没有 id 无法跳转，
 * 没有标题列表里认不出），其余字段缺失给默认值——旧库可能没有后来新增的字段。
 */
internal object NoteJson {

    /** 解一条笔记；返回 null 表示这条坏到无法使用。 */
    fun decodeNote(element: JsonElement): NoteView? {
        val obj = element as? JsonObject ?: return null
        val id = obj.stringOrNull("id") ?: return null
        val title = obj.stringOrNull("title") ?: return null
        val bodyMd = obj.stringOrNull("bodyMd") ?: ""
        return NoteView(
            id = id,
            title = title,
            bodyMd = bodyMd,
            notebook = obj.stringOrNull("notebook"),
            tags = (obj["tags"] as? JsonArray)?.mapNotNull { it.contentOrNullSafe() } ?: emptyList(),
            isPinned = obj["isPinned"]?.jsonPrimitiveOrNull()?.booleanOrNull ?: false,
            isFavorite = obj["isFavorite"]?.jsonPrimitiveOrNull()?.booleanOrNull ?: false,
            archivedAt = obj["archivedAt"]?.jsonPrimitiveOrNull()?.longOrNull,
            sourceMaterialId = obj.stringOrNull("sourceMaterialId"),
            currentRevision = obj["currentRevision"]?.jsonPrimitiveOrNull()?.longOrNull ?: 1,
            createdAt = obj["createdAt"]?.jsonPrimitiveOrNull()?.longOrNull ?: 0,
            updatedAt = obj["updatedAt"]?.jsonPrimitiveOrNull()?.longOrNull ?: 0,
            isDeleted = obj["isDeleted"]?.jsonPrimitiveOrNull()?.booleanOrNull ?: false,
            deletedAt = obj["deletedAt"]?.jsonPrimitiveOrNull()?.longOrNull,
            excludeFromProfile = obj["excludeFromProfile"]?.jsonPrimitiveOrNull()?.booleanOrNull ?: false,
        )
    }

    /** 解一条修订；缺 noteId / revision 的条目没有意义，直接丢弃。 */
    fun decodeRevision(element: JsonElement): NoteRevision? {
        val obj = element as? JsonObject ?: return null
        val noteId = obj.stringOrNull("noteId") ?: return null
        val revision = obj["revision"]?.jsonPrimitiveOrNull()?.longOrNull ?: return null
        return NoteRevision(
            noteId = noteId,
            revision = revision,
            title = obj.stringOrNull("title") ?: "",
            bodyMd = obj.stringOrNull("bodyMd") ?: "",
            savedAt = obj["savedAt"]?.jsonPrimitiveOrNull()?.longOrNull ?: 0,
        )
    }

    /** 全字段写出（含默认值）：本机文件要能原样读回，也要能再导回桌面。 */
    fun encodeNote(note: NoteView): JsonObject = buildJsonObject {
        put("id", note.id)
        put("title", note.title)
        put("bodyMd", note.bodyMd)
        put("notebook", note.notebook)
        put("tags", buildJsonArray { note.tags.forEach { add(JsonPrimitive(it)) } })
        put("isPinned", note.isPinned)
        put("isFavorite", note.isFavorite)
        put("archivedAt", note.archivedAt)
        put("sourceMaterialId", note.sourceMaterialId)
        put("currentRevision", note.currentRevision)
        put("createdAt", note.createdAt)
        put("updatedAt", note.updatedAt)
        put("isDeleted", note.isDeleted)
        put("deletedAt", note.deletedAt)
        put("excludeFromProfile", note.excludeFromProfile)
    }

    fun encodeRevision(revision: NoteRevision): JsonObject = buildJsonObject {
        put("noteId", revision.noteId)
        put("revision", revision.revision)
        put("title", revision.title)
        put("bodyMd", revision.bodyMd)
        put("savedAt", revision.savedAt)
    }

    private fun JsonObject.stringOrNull(key: String): String? =
        (this[key] as? JsonPrimitive)?.contentOrNullSafe()

    private fun JsonElement.jsonPrimitiveOrNull(): JsonPrimitive? = this as? JsonPrimitive

    private fun JsonElement.contentOrNullSafe(): String? {
        val primitive = this as? JsonPrimitive ?: return null
        return if (primitive is JsonNull) null else primitive.content
    }
}
