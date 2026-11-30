package com.knowflick.app.data

import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.domain.NoteMarkdownParser

/** 笔记导入：JSON 备份走共享解码，其余走 Markdown 规则解析。 */
object NoteImport {
    const val MAX_BYTES = 32 * 1024 * 1024

    fun parse(content: String, fileName: String? = null): List<KnowledgeCard> {
        val text = content.trim()
        if (text.isEmpty()) return emptyList()
        // 笔记文件不走卡片解析（P3-5.1 接线）：它进这里只会被当卡片存起来，
        // 用户看到的就不是自己写的那篇文档。调用方要先用 ImportRouter 判断类型，
        // 笔记应交给 ImportRouter.decodeNoteFile。
        if (ImportRouter.detect(content, fileName) == ImportRouter.Content.NOTES) {
            return emptyList()
        }
        val json = fileName?.lowercase()?.endsWith(".json") == true ||
            text.startsWith("{") ||
            text.startsWith("[")
        return if (json) CardFileIO.decodeListSalvaging(text) else NoteMarkdownParser.parse(text)
    }
}
