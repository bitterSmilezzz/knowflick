package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * 修订语义（P3-5.2）。
 *
 * 这些断言对应 [docs/NOTES_MODEL.md] 的「修订语义」一节，也是安卓与桌面共用的口径：
 * 改错任何一条，用户会遇到「改完保存了，重启还是旧的」或「别人的旧草稿把我的新内容冲掉」。
 */
class NoteEditingTest {

    private fun note(
        id: String = "n1",
        title: String = "原标题",
        bodyMd: String = "原正文",
        revision: Long = 3,
        updatedAt: Long = 100,
    ) = NoteView(
        id = id,
        title = title,
        bodyMd = bodyMd,
        currentRevision = revision,
        updatedAt = updatedAt,
    )

    /** 内容有变化：追加修订 N+1，当前态与修订行同时产出。 */
    @Test
    fun contentChangeAppendsNextRevision() {
        val current = note(revision = 3)
        val plan = NoteEditing.plan(current, baseRevision = 3, title = "新标题", bodyMd = "新正文", now = 900)

        assertTrue(plan is NoteEditPlan.Append, "内容变了必须追加一版")
        val append = plan as NoteEditPlan.Append
        assertEquals(4, append.note.currentRevision)
        assertEquals("新标题", append.note.title)
        assertEquals("新正文", append.note.bodyMd)
        assertEquals(900, append.note.updatedAt)
        assertEquals(4, append.revision.revision)
        assertEquals("n1", append.revision.noteId)
        assertEquals(900, append.revision.savedAt)
        // 修订行记的必须是**新内容**：记成旧内容，回退时看到的就是错的。
        assertEquals("新标题", append.revision.title)
        assertEquals("新正文", append.revision.bodyMd)
    }

    /** 只改标题也算内容变化——标题是用户写的东西，不是元数据。 */
    @Test
    fun titleOnlyChangeStillAppends() {
        val plan = NoteEditing.plan(note(revision = 2), baseRevision = 2, title = "改过的标题", bodyMd = "原正文", now = 5)
        assertTrue(plan is NoteEditPlan.Append)
        assertEquals(3, (plan as NoteEditPlan.Append).note.currentRevision)
    }

    /** 内容一个字都没改：不追加修订（否则每按一次保存就多一版噪音）。 */
    @Test
    fun identicalContentAppendsNothing() {
        val current = note(revision = 4)
        val plan = NoteEditing.plan(current, baseRevision = 4, title = current.title, bodyMd = current.bodyMd, now = 999)
        assertEquals(NoteEditPlan.Unchanged, plan)
    }

    /** 旧草稿：基修订号不是当前修订号 → 拒绝，并带回当前值供界面说明。 */
    @Test
    fun staleDraftIsRejectedWithCurrentRevision() {
        val plan = NoteEditing.plan(note(revision = 5), baseRevision = 4, title = "旧草稿", bodyMd = "旧内容", now = 1)
        assertEquals(NoteEditPlan.Conflict(5), plan)
    }

    /** 基修订号比当前大也算不一致：不能凭空造一个未来的修订号。 */
    @Test
    fun futureBaseRevisionIsAlsoRejected() {
        val plan = NoteEditing.plan(note(revision = 2), baseRevision = 9, title = "x", bodyMd = "y", now = 1)
        assertEquals(NoteEditPlan.Conflict(2), plan)
    }

    /** 新建笔记（currentRevision = 0）第一次保存得到 1，不是 0 也不是 2。 */
    @Test
    fun newNoteStartsAtRevisionOne() {
        val draft = NoteView(id = "new", title = "", bodyMd = "", currentRevision = 0)
        val plan = NoteEditing.plan(draft, baseRevision = 0, title = "第一篇", bodyMd = "正文", now = 7)
        assertTrue(plan is NoteEditPlan.Append)
        assertEquals(1, (plan as NoteEditPlan.Append).note.currentRevision)
    }

    /** 冲突文案要带当前修订号：只说「冲突了」用户不知道该怎么恢复。 */
    @Test
    fun conflictMessageCarriesCurrentRevision() {
        val message = NoteEditing.conflictMessage(12)
        assertTrue(message.contains("12"), "文案里应有当前修订号，实际：$message")
    }
}
