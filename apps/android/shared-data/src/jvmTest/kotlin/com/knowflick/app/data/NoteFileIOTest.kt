package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * notes.json 解码（P3-5.1 的接线）。
 *
 * 这一档存在的理由：此前 Android 只有卡片解码器，它只认 {cards:[...]}，
 * 会把整份 notes.json 当成空列表丢掉——用户以为「能读笔记」，实际一条都没进来。
 */
class NoteFileIOTest {
    private val desktopExport = """
        [
          {
            "id": "n1",
            "title": "第一篇",
            "bodyMd": "正文里引用 [[n2#b7]] 与嵌入 ![[n3#b9]]",
            "notebook": "工作",
            "tags": ["项目", "会议"],
            "isPinned": true,
            "isFavorite": false,
            "archivedAt": null,
            "sourceMaterialId": null,
            "currentRevision": 3,
            "createdAt": 100,
            "updatedAt": 200,
            "isDeleted": false,
            "deletedAt": null,
            "excludeFromProfile": false
          },
          {
            "id": "n2",
            "title": "第二篇",
            "bodyMd": "另一篇",
            "currentRevision": 1,
            "createdAt": 300,
            "updatedAt": 400,
            "isDeleted": true,
            "deletedAt": 500
          }
        ]
    """.trimIndent()

    @Test
    fun decodesDesktopNotesJson() {
        val decoded = NoteFileIO.decode(desktopExport)
        assertEquals(2, decoded.notes.size)
        assertEquals(0, decoded.skipped)
        val first = decoded.notes[0]
        assertEquals("n1", first.id)
        assertEquals("第一篇", first.title)
        assertEquals("工作", first.notebook)
        assertEquals(listOf("项目", "会议"), first.tags)
        assertTrue(first.isPinned)
        assertEquals(3L, first.currentRevision)
        // 缺字段给默认值：旧库没有后来新增的字段，不该让整条作废。
        assertFalse(decoded.notes[1].isFavorite)
        assertTrue(decoded.notes[1].isDeleted)
    }

    /** 信封形态 {notes:[...]} 也要认——备份包里就是这种形状。 */
    @Test
    fun decodesEnvelopeShape() {
        val text = """{"notes":[{"id":"n1","title":"信封里的笔记","bodyMd":"正文"}]}"""
        val decoded = NoteFileIO.decode(text)
        assertEquals(1, decoded.notes.size)
        assertEquals("信封里的笔记", decoded.notes[0].title)
    }

    /**
     * 坏条目要跳过并计数，不能让整份笔记读不出来。
     * 但也不能静默：skipped 大于 0 时回执要能说清丢了什么。
     */
    @Test
    fun skipsBrokenEntriesButKeepsGoodOnes() {
        val text = """
            [
              {"id":"good","title":"好的","bodyMd":"正文"},
              {"title":"缺 id 的坏条目"},
              {"id":"no-title"},
              {"id":"bad-but-ok","title":"缺字段但可解析"}
            ]
        """.trimIndent()
        val decoded = NoteFileIO.decode(text)
        assertEquals(2, decoded.notes.size)
        assertEquals(2, decoded.skipped)
        assertEquals(listOf("good", "bad-but-ok"), decoded.notes.map { it.id })
    }

    /** 完全无法解析的输入返回空，不抛异常——导入入口不该因为一个坏文件崩掉。 */
    @Test
    fun invalidJsonReturnsEmptyWithoutThrowing() {
        for (text in listOf("", "不是 JSON", "{\"a\":1}", "42")) {
            val decoded = NoteFileIO.decode(text)
            assertEquals(0, decoded.notes.size, "输入 $text 应解出空列表")
        }
    }

    /** 主列表排除回收站与归档；置顶优先、其余按更新时间倒序。 */
    @Test
    fun visibleListExcludesTrashedAndArchived() {
        val notes = listOf(
            NoteView(id = "a", title = "A", bodyMd = "", updatedAt = 100),
            NoteView(id = "b", title = "B", bodyMd = "", isPinned = true, updatedAt = 50),
            NoteView(id = "c", title = "C", bodyMd = "", archivedAt = 10),
            NoteView(id = "d", title = "D", bodyMd = "", isDeleted = true, deletedAt = 20),
            NoteView(id = "e", title = "E", bodyMd = "", updatedAt = 300),
        )
        val visible = NoteList.visible(notes)
        assertEquals(listOf("b", "e", "a"), visible.map { it.id })
        assertEquals(listOf("d"), NoteList.trashed(notes).map { it.id })
    }

    /** 块引用解析到目标：指向存在的笔记为 true，指向不存在为 false，但都要保留。 */
    @Test
    fun resolvesReferencesAgainstNoteSet() {
        val notes = listOf(NoteView(id = "n2", title = "存在", bodyMd = ""))
        val items = NoteReferences.resolve("[[n2#b7]] 与 [[n9#b8]] 与 ![[n3#b9]]", notes)
        assertEquals(3, items.size)
        assertTrue(items[0].exists)
        assertFalse(items[1].exists)
        assertFalse(items[2].exists)
        assertTrue(items[2].reference.embed)
    }
}
