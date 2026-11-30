package com.knowflick.app.data

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * 导入分流（P3-5.1 接线）。
 *
 * 核心边界：笔记不能进入卡片的返回类型，否则会被当成卡片存进卡片库——
 * 用户看到的就不再是自己写的那篇文档。
 */
class ImportRouterTest {
    @Test
    fun detectsDesktopNotesArray() {
        val text = """[{"id":"n1","title":"标题","bodyMd":"正文"}]"""
        assertEquals(ImportRouter.Content.NOTES, ImportRouter.detect(text))
    }

    @Test
    fun detectsNotesEnvelope() {
        assertEquals(ImportRouter.Content.NOTES, ImportRouter.detect("""{"notes":[{"id":"n1","title":"t","bodyMd":""}]}"""))
    }

    @Test
    fun detectsCardsEnvelopeAndBareArray() {
        assertEquals(ImportRouter.Content.CARDS, ImportRouter.detect("""{"cards":[{"headline":"标题"}]}"""))
        assertEquals(ImportRouter.Content.CARDS, ImportRouter.detect("""[{"headline":"卡片主张"}]"""))
    }

    /** Markdown 不能被当成 JSON：正文里可能含花括号或数组片段。 */
    @Test
    fun markdownIsOther() {
        assertEquals(ImportRouter.Content.OTHER, ImportRouter.detect("# 标题\n\n正文里有 [a, b]"))
        assertEquals(ImportRouter.Content.OTHER, ImportRouter.detect(""))
        assertEquals(ImportRouter.Content.OTHER, ImportRouter.detect("不是 JSON"))
    }

    /**
     * 空数组与认不出的对象按文件名兜底——内容没线索时，文件名是唯一可用信号。
     * 但这是弱证据，只在内容判不出来时用。
     */
    @Test
    fun fallsBackToFileNameOnlyWhenContentIsAmbiguous() {
        assertEquals(ImportRouter.Content.NOTES, ImportRouter.detect("[]", "notes.json"))
        assertEquals(ImportRouter.Content.CARDS, ImportRouter.detect("[]", "cards.json"))
        assertEquals(ImportRouter.Content.OTHER, ImportRouter.detect("[]", "other.json"))
        // 内容明确时不看文件名：内容优先。
        assertEquals(ImportRouter.Content.CARDS, ImportRouter.detect("""{"cards":[]}""", "notes.json"))
    }

    /**
     * decodeNoteFile 在类型不对时返回空——调用方据此提示「这份文件里没有笔记」，
     * 而不是把卡片内容硬塞进笔记模型。
     */
    /**
     * NoteImport 遇到笔记文件必须返回空卡片列表。
     *
     * 这条守的是「笔记不会被当成卡片存进卡片库」——若只靠调用方自觉，
     * 任何一处直接调 NoteImport.parse 的地方都会重新引入这个错误。
     */
    @Test
    fun noteImportRefusesNoteFiles() {
        val notes = """[{"id":"n1","title":"笔记","bodyMd":"正文"}]"""
        assertTrue(NoteImport.parse(notes, "notes.json").isEmpty(), "笔记文件不该被解析成卡片")
        // 卡片文件仍然照常解析，别把正常路径一起挡住。
        val cards = """[{"headline":"卡片主张","details":"解析","category":"默认"}]"""
        assertTrue(NoteImport.parse(cards, "cards.json").isNotEmpty(), "卡片文件仍应正常解析")
    }

    @Test
    fun decodeNoteFileRefusesCards() {
        val cards = """{"cards":[{"headline":"卡片"}]}"""
        val decoded = ImportRouter.decodeNoteFile(cards)
        assertEquals(0, decoded.notes.size)
        assertTrue(decoded.skipped == 0)

        val notes = """[{"id":"n1","title":"笔记","bodyMd":"正文"}]"""
        assertEquals(1, ImportRouter.decodeNoteFile(notes).notes.size)
    }
}
