package com.knowflick.app.data

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 笔记列表载入（P3-5.1 接线的判断层）。
 *
 * 抽出来单独测的理由：ViewModel 依赖 Android 运行时，而「收哪个文件、空列表怎么报」
 * 恰恰是最该被钉住的判断。这三条口径任何一条写错，用户都会看到误导性的空白。
 */
class NoteListLoaderTest {
    private val desktopNotes = """[{"id":"n1","title":"笔记","bodyMd":"正文"}]"""

    @Test
    fun loadsDesktopNotes() {
        val outcome = NoteListLoader.load("notes.json", desktopNotes)
        assertTrue(outcome.ok)
        assertEquals(1, outcome.notes.size)
        assertEquals(0, outcome.skipped)
        assertEquals("笔记", outcome.notes[0].title)
    }

    /** 选错文件要报错，不能显示空列表——空列表会让用户以为「导进来了但没内容」。 */
    @Test
    fun refusesCardFilesWithExplicitError() {
        val cards = """{"cards":[{"headline":"卡片"}]}"""
        val outcome = NoteListLoader.load("cards.json", cards)
        assertNotNull(outcome.error, "卡片文件应给出明确错误")
        assertEquals(0, outcome.notes.size)
        // 错误文案要指路，不能只说「不对」。
        assertTrue(outcome.error!!.contains("notes.json"))
    }

    /** 能解出 0 条也如实说，不假装成功。 */
    @Test
    fun emptyNoteFileReportsInsteadOfSilentSuccess() {
        val outcome = NoteListLoader.load("notes.json", "[]")
        assertEquals(0, outcome.notes.size)
        assertNotNull(outcome.error, "解出 0 条时必须报错而不是静默成功")
    }

    /** 坏条目跳过但计数带出去：静默丢弃是最糟的结果。 */
    @Test
    fun propagatesSkippedCount() {
        val mixed = """[{"id":"good","title":"好的","bodyMd":""},{"title":"缺 id 的坏条目"}]"""
        val outcome = NoteListLoader.load("notes.json", mixed)
        assertEquals(1, outcome.notes.size)
        assertEquals(1, outcome.skipped)
        assertNull(outcome.error)
    }

    /** Markdown 不是笔记文件：它没有 id/title 结构，硬读只会得到空列表。 */
    @Test
    fun markdownIsNotNoteFile() {
        val outcome = NoteListLoader.load("note.md", "# 标题\n\n正文")
        assertNotNull(outcome.error)
        assertEquals(0, outcome.notes.size)
    }
}
