package com.knowflick.app.data

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject

/**
 * 导入文件的分流（P3-5.1 接线）。
 *
 * 为什么需要分流而不是让 NoteImport 自己判断类型：
 * 导入面板（NotesImportSheet）拿到的是 `List<KnowledgeCard>`，它会把这些内容当**卡片**
 * 展示并写进卡片库。笔记一旦混进那条链路，就会被当成卡片存起来——用户看到的
 * 不再是自己写的那篇文档。所以笔记必须走**另一条路**，不能复用卡片的返回类型。
 */
object ImportRouter {
    /** 文件里到底是什么。 */
    enum class Content {
        /** 桌面的 notes.json（笔记数组或 {notes:[...]} 信封）。 */
        NOTES,
        /** 卡片：{cards:[...]} 信封或裸数组。 */
        CARDS,
        /** 两者都不像（Markdown 等）。 */
        OTHER,
    }

    /**
     * 判断文件类型。
     *
     * 只看**顶层键**，不看内容字段：解析整份文件来猜类型，遇到大文件会白读一遍；
     * 而顶层键足以区分两种格式。
     */
    fun detect(text: String, fileName: String? = null): Content {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return Content.OTHER
        // Markdown 优先：以 # 或普通文字开头的文件不该因为里面含 JSON 片段就被当成 JSON。
        if (!trimmed.startsWith("[") && !trimmed.startsWith("{")) return Content.OTHER
        val root = runCatching { Json.parseToJsonElement(trimmed) }.getOrNull() ?: return Content.OTHER
        return when (root) {
            is JsonArray -> {
                // 裸数组：看第一个元素有没有笔记专有字段（bodyMd）还是卡片专有字段（headline）。
                // 空数组**也要走文件名兜底**——直接 return OTHER 会让空文件完全没线索，
                // 而用户给的文件名恰恰是那时唯一的信号（本轮用例就抓到了这一处）。
                val first = root.firstOrNull() as? JsonObject
                when {
                    first == null -> byFileName(fileName)
                    first.containsKey("bodyMd") -> Content.NOTES
                    first.containsKey("headline") -> Content.CARDS
                    else -> byFileName(fileName)
                }
            }
            is JsonObject -> when {
                root.containsKey("notes") -> Content.NOTES
                root.containsKey("cards") -> Content.CARDS
                else -> byFileName(fileName)
            }
            else -> Content.OTHER
        }
    }

    private fun byFileName(fileName: String?): Content {
        val name = fileName?.lowercase() ?: return Content.OTHER
        // 文件名是弱证据：只在内容判不出来时用。
        return if (name.contains("note")) Content.NOTES else if (name.contains("card")) Content.CARDS else Content.OTHER
    }

    /** 解码笔记；类型不对时返回空，调用方据此提示「这份文件里没有笔记」。 */
    fun decodeNoteFile(text: String): NoteFileIO.DecodedNotes =
        if (detect(text) == Content.NOTES) NoteFileIO.decode(text) else NoteFileIO.DecodedNotes(emptyList(), 0)
}
