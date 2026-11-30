package com.knowflick.app.data

import com.knowflick.app.domain.BlockReference
import com.knowflick.app.domain.NoteBlocks
import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

/**
 * 读桌面导出的 `notes.json`（P3-5.1 的接线）。
 *
 * 为什么单独一个解码器而不是走 [CardFileIO]：桌面那边的 notes.json 是**笔记数组**，
 * 卡片解码器只认 `{cards: [...]}`，会把整份笔记当成空列表丢掉——
 * 用户会以为「安卓能读笔记」，实际一条都没进来。
 *
 * 解码策略与 CardFileIO 一致：**逐条挽救**。一条坏笔记不该让整份笔记读不出来，
 * 但坏到无法解析的条目要能被调用方知道（[DecodedNotes.skipped]）。
 */
object NoteFileIO {
    /** 与 CardFileIO 同一上限：两侧都读同一个外部文件，限制不该不一致。 */
    const val MAX_IMPORT_BYTES: Int = 25 * 1024 * 1024

    /** 解码结果。skipped 是被丢弃的条目数，回执要能说清丢了什么。 */
    data class DecodedNotes(val notes: List<NoteView>, val skipped: Int)

    /**
     * 解析 notes.json。
     *
     * 顶层必须是数组；也接受 `{notes: [...]}` 信封（与备份包里的形态一致）。
     * 无法解析的条目计入 skipped 而不是抛错——整份失败会让用户连一篇都读不到。
     */
    fun decode(text: String): DecodedNotes {
        val root = runCatching { Json.parseToJsonElement(text) }.getOrNull()
            ?: return DecodedNotes(emptyList(), 0)
        val array: JsonArray = when (root) {
            is JsonArray -> root
            is JsonObject -> (root["notes"] as? JsonArray) ?: return DecodedNotes(emptyList(), 0)
            else -> return DecodedNotes(emptyList(), 0)
        }
        var skipped = 0
        val notes = array.mapNotNull { element ->
            decodeOne(element) ?: run {
                skipped++
                null
            }
        }
        return DecodedNotes(notes, skipped)
    }

    /**
     * 解一条笔记。id 与标题缺失视为坏条目（没有 id 就无法跳转，没有标题列表里没法认）。
     * 其余字段给默认值：旧库可能没有后来新增的字段，缺字段不该让整条作废。
     */
    private fun decodeOne(element: kotlinx.serialization.json.JsonElement): NoteView? {
        val obj = element as? JsonObject ?: return null
        val id = obj.stringOrNull("id") ?: return null
        val title = obj.stringOrNull("title") ?: return null
        val bodyMd = obj.stringOrNull("bodyMd") ?: ""
        return NoteView(
            id = id,
            title = title,
            bodyMd = bodyMd,
            notebook = obj.stringOrNull("notebook"),
            tags = (obj["tags"] as? JsonArray)?.mapNotNull { it.jsonPrimitive.contentOrNullSafe() } ?: emptyList(),
            isPinned = obj["isPinned"]?.jsonPrimitive?.booleanOrNull ?: false,
            isFavorite = obj["isFavorite"]?.jsonPrimitive?.booleanOrNull ?: false,
            archivedAt = obj["archivedAt"]?.jsonPrimitive?.longOrNull,
            sourceMaterialId = obj.stringOrNull("sourceMaterialId"),
            currentRevision = obj["currentRevision"]?.jsonPrimitive?.longOrNull ?: 1,
            createdAt = obj["createdAt"]?.jsonPrimitive?.longOrNull ?: 0,
            updatedAt = obj["updatedAt"]?.jsonPrimitive?.longOrNull ?: 0,
            isDeleted = obj["isDeleted"]?.jsonPrimitive?.booleanOrNull ?: false,
            deletedAt = obj["deletedAt"]?.jsonPrimitive?.longOrNull,
            excludeFromProfile = obj["excludeFromProfile"]?.jsonPrimitive?.booleanOrNull ?: false,
        )
    }

    private fun JsonObject.stringOrNull(key: String): String? =
        (this[key] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNullSafe()

    private fun kotlinx.serialization.json.JsonPrimitive.contentOrNullSafe(): String? =
        if (this is kotlinx.serialization.json.JsonNull) null else content
}

/** 列表里要显示的笔记：回收站与归档都不该混进主列表（与桌面的过滤口径一致）。 */
object NoteList {
    /** 主列表：只看未删除、未归档的。 */
    fun visible(notes: List<NoteView>): List<NoteView> =
        notes.filter { it.isLive && it.archivedAt == null }
            .sortedWith(compareByDescending<NoteView> { it.isPinned }.thenByDescending { it.updatedAt })

    /** 回收站里的：能看见、能恢复，但不参与正常浏览。 */
    fun trashed(notes: List<NoteView>): List<NoteView> =
        notes.filter { !it.isLive }.sortedByDescending { it.deletedAt ?: 0 }
}

/** 一条块引用的解析结果 + 它指向的目标在不在（判断交给调用方，见 NoteBlocks 注释）。 */
data class ResolvedBlockReference(
    val reference: BlockReference,
    val exists: Boolean,
)

/**
 * 把正文里的块引用对到当前笔记集合上。
 *
 * 与 [NoteBlocks] 的分工：那边只解析语法，这边负责「目标在不在」。
 * 分开是为了让语法解析可以脱离数据单测。
 */
object NoteReferences {
    fun resolve(bodyMd: String, notes: List<NoteView>): List<ResolvedBlockReference> {
        val byId = notes.associateBy { it.id }
        return NoteBlocks.extract(bodyMd).map { ref ->
            ResolvedBlockReference(reference = ref, exists = byId.containsKey(ref.noteId))
        }
    }
}
