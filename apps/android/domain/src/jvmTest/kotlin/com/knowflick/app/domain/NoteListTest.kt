package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals

/**
 * 笔记列表的筛选与排序（P3-5.1）。
 *
 * 规则与桌面端一致：排除回收站与归档、置顶优先、其余按更新时间倒序。
 * 放在 :domain 是因为这是显示规则——界面不该为排个序去依赖存储层。
 */
class NoteListTest {
    private val notes = listOf(
        NoteView(id = "a", title = "A", bodyMd = "", updatedAt = 100),
        NoteView(id = "b", title = "B", bodyMd = "", isPinned = true, updatedAt = 50),
        NoteView(id = "c", title = "C", bodyMd = "", archivedAt = 10),
        NoteView(id = "d", title = "D", bodyMd = "", isDeleted = true, deletedAt = 20),
        NoteView(id = "e", title = "E", bodyMd = "", updatedAt = 300),
    )

    @Test
    fun visibleExcludesTrashedAndArchived() {
        assertEquals(listOf("b", "e", "a"), NoteList.visible(notes).map { it.id })
    }

    /** 回收站单独一档：能看见但不混进主列表。 */
    @Test
    fun trashedIsSeparate() {
        assertEquals(listOf("d"), NoteList.trashed(notes).map { it.id })
        assertEquals(0, NoteList.visible(NoteList.trashed(notes)).size)
    }

    /** 置顶优先，其次按更新时间倒序——与桌面同一口径。 */
    @Test
    fun pinnedFirstThenByUpdatedAt() {
        val list = listOf(
            NoteView(id = "old", title = "", bodyMd = "", updatedAt = 10),
            NoteView(id = "new", title = "", bodyMd = "", updatedAt = 900),
            NoteView(id = "pin", title = "", bodyMd = "", isPinned = true, updatedAt = 1),
        )
        assertEquals(listOf("pin", "new", "old"), NoteList.visible(list).map { it.id })
    }

    @Test
    fun emptyListStaysEmpty() {
        assertEquals(0, NoteList.visible(emptyList()).size)
        assertEquals(0, NoteList.trashed(emptyList()).size)
    }
}
