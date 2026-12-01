package com.knowflick.app.data

import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 导出必须能被桌面读回（P3-5.3 的前置）。
 *
 * 这里用**安卓自己的解码器**做往返校验：它能读回说明结构自洽；
 * 与桌面字段的对齐另由 NoteEditingParityTest 那套对拍保证。
 * 只验「能读回」是不够的——还要验条数、顺序稳定、缺修订会警告。
 */
class NoteExportTest {
    private fun note(id: String, revision: Long = 1, body: String = "正文") =
        NoteView(id = id, title = "标题 " + id, bodyMd = body, currentRevision = revision)

    private fun revision(noteId: String, revision: Long) =
        NoteRevision(noteId = noteId, revision = revision, title = "标题 " + noteId, bodyMd = "正文", savedAt = 100)

    /** 导出 → 用自己的解码器读回：条数与内容都要对得上。 */
    @Test
    fun exportedNotesDecodeBackWithSameContent() {
        val notes = listOf(note("n2"), note("n1"))
        val revisions = listOf(revision("n1", 1), revision("n2", 1))
        val bundle = NoteExport.encode(notes, revisions)
        assertEquals(2, bundle.noteCount)
        assertEquals(2, bundle.revisionCount)
        assertNull("每篇都有当前修订的历史行时不该警告", bundle.warning)

        val decoded = NoteFileIO.decode(bundle.notesJson)
        assertEquals(2, decoded.notes.size)
        assertEquals(0, decoded.skipped)
        // 按 id 排序：同一份内容每次导出应是同一份字节
        assertEquals(listOf("n1", "n2"), decoded.notes.map { it.id })
        assertTrue(decoded.notes.all { it.title.startsWith("标题 ") })
    }

    /** 修订那一份也要能被解出来，且顺序是按 (noteId, revision) 升序。 */
    @Test
    fun exportedRevisionsAreOrderedAndDecodable() {
        val notes = listOf(note("n1", revision = 2))
        val revisions = listOf(revision("n1", 2), revision("n1", 1))
        val bundle = NoteExport.encode(notes, revisions)
        val array = Json.parseToJsonElement(bundle.revisionsJson) as JsonArray
        val decoded = array.mapNotNull { NoteJson.decodeRevision(it) }
        assertEquals(2, decoded.size)
        assertEquals(listOf(1L, 2L), decoded.map { it.revision })
    }

    /** 同一份输入导出两次，字节必须完全相同（便于用户与 CI 比对）。 */
    @Test
    fun exportIsStableForTheSameInput() {
        val notes = listOf(note("b"), note("a"))
        val revisions = listOf(revision("b", 1), revision("a", 1))
        val first = NoteExport.encode(notes, revisions)
        val second = NoteExport.encode(notes.reversed(), revisions.reversed())
        assertEquals(first.notesJson, second.notesJson)
        assertEquals(first.revisionsJson, second.revisionsJson)
    }

    /**
     * 缺当前修订那一版的历史行**不该**报警。
     *
     * 这条是对一次判断错误的纠正：我曾以为桌面 validateNoteRevisions 要求当前修订必须有
     * 历史行，用桌面真实校验试过才发现它只在遇到那一行时才比内容。报警会逼用户
     * 为一个不存在的错误去重存一遍。谁若把 warning 改回「缺当前版就报」，这条会红。
     */
    @Test
    fun missingCurrentRevisionHistoryIsNotWarned() {
        val notes = listOf(note("n1", revision = 3), note("n2", revision = 1))
        val revisions = listOf(revision("n2", 1))
        val bundle = NoteExport.encode(notes, revisions)
        assertNull("缺当前版历史行不会被桌面拒绝，不该报警", bundle.warning)
    }

    /** 空库导出空数组而不是崩溃：新装机的用户第一次点导出不该报错。 */
    @Test
    fun emptyLibraryExportsEmptyArrays() {
        val bundle = NoteExport.encode(emptyList(), emptyList())
        assertEquals("[]", bundle.notesJson)
        assertEquals("[]", bundle.revisionsJson)
        assertEquals(0, bundle.noteCount)
        assertNull(bundle.warning)
    }
}
