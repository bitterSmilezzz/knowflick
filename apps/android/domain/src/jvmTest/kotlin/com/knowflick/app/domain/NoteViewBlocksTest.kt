package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * 块引用解析（P3-5.1）。
 *
 * 这一组只验解析，不验渲染——渲染依赖桌面端的 Markdown 管线，
 * 安卓这边只负责「点了能跳到对的地方」。
 */
class NoteViewBlocksTest {
    @Test
    fun extractsReferenceAndEmbed() {
        val body = "见 [[n2#b7]] 与嵌入 ![[n3#b9]]"
        val items = NoteBlocks.extract(body)
        assertEquals(2, items.size)
        assertEquals(BlockReference("n2", "b7", embed = false), items[0])
        assertEquals(BlockReference("n3", "b9", embed = true), items[1])
    }

    /**
     * 自定义语法里的方括号容易误判：正文里普通的 `[链接](url)` 或 `[[双括号]]`
     * 都不是块引用，除非带 `#` 且两段都是合法 id。
     */
    @Test
    fun ignoresOrdinaryMarkdownLinksAndMalformedReferences() {
        val body = """
            [普通链接](https://example.org)
            [[只有一层]]
            [[n1#]]
            [[#b1]]
            [[含 空格#b1]]
        """.trimIndent()
        assertTrue(NoteBlocks.extract(body).isEmpty())
    }

    /**
     * 同一篇里重复引用同一个块要各自保留：它们可能出现在不同段落，
     * 合并会让「跳转到第几处」失效。
     */
    @Test
    fun keepsDuplicates() {
        val items = NoteBlocks.extract("[[n1#b1]] 和又一次 [[n1#b1]]")
        assertEquals(2, items.size)
    }

    @Test
    fun stripAllRemovesReferencesButKeepsOtherText() {
        val body = "前文 [[n2#b7]] 后文 ![[n3#b9]] 结尾"
        val stripped = NoteBlocks.stripAll(body)
        assertFalse(stripped.contains("[[n2#b7]]"))
        assertFalse(stripped.contains("![[n3#b9]]"))
        assertTrue(stripped.contains("前文"))
        assertTrue(stripped.contains("结尾"))
    }

    /** 回收站里的笔记不该算「活着」，但对象本身仍要能构造出来（用户可能想恢复）。 */
    @Test
    fun deletedNoteIsNotLive() {
        val live = NoteView(id = "n1", title = "标题", bodyMd = "正文")
        val trashed = live.copy(id = "n2", isDeleted = true, deletedAt = 1000)
        assertTrue(live.isLive)
        assertFalse(trashed.isLive)
    }
}
