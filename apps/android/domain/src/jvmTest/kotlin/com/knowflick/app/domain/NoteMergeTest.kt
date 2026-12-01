package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * 导入合并（P3-5.2）。
 *
 * 核心承诺只有一条：**重复导入不覆盖本地改动**。
 * 覆盖的代价是用户刚写的字没了，而他看到的只是一句「导入完成」。
 */
class NoteMergeTest {

    private fun imported(
        id: String = "n1",
        title: String = "桌面标题",
        bodyMd: String = "桌面正文",
        revision: Long = 7,
    ) = NoteView(id = id, title = title, bodyMd = bodyMd, currentRevision = revision)

    /** 本地没有这个 id：插入，并保留文件里的修订号。 */
    @Test
    fun insertsNewNoteAndKeepsImportedRevision() {
        val plan = NoteMerge.plan(emptyList(), imported(revision = 7), now = 100)
        assertTrue(plan is NoteMergePlan.Insert)
        val insert = plan as NoteMergePlan.Insert
        assertEquals(7, insert.note.currentRevision)
        assertEquals(7, insert.baseline.revision)
        assertEquals("桌面标题", insert.baseline.title)
        assertEquals("桌面正文", insert.baseline.bodyMd)
        // 基线修订行的时间是「导入那一刻」，不是文件里的 updatedAt——它记录的是本机历史起点。
        assertEquals(100, insert.baseline.savedAt)
    }

    /** 文件里的修订号非法（0 / 负数）时归一到 1：修订号从 1 起，这是契约。 */
    @Test
    fun normalizesIllegalImportedRevision() {
        val plan = NoteMerge.plan(emptyList(), imported(revision = 0), now = 1)
        assertTrue(plan is NoteMergePlan.Insert)
        assertEquals(1, (plan as NoteMergePlan.Insert).note.currentRevision)
        assertEquals(1, plan.baseline.revision)
    }

    /** 重复导入同一份文件、内容一致：什么都不做（不插第二篇，也不多一条修订）。 */
    @Test
    fun identicalDuplicateIsNoOp() {
        val local = listOf(NoteView(id = "n1", title = "桌面标题", bodyMd = "桌面正文", currentRevision = 7))
        assertEquals(NoteMergePlan.Unchanged, NoteMerge.plan(local, imported(), now = 5))
    }

    /** 本地改过：内容不同 → 保留本地，把两边的修订号带出去。 */
    @Test
    fun localEditsAreNeverOverwritten() {
        val local = listOf(NoteView(id = "n1", title = "我在手机上改的", bodyMd = "本机正文", currentRevision = 9))
        val plan = NoteMerge.plan(local, imported(revision = 7), now = 5)
        assertEquals(NoteMergePlan.KeptLocal("n1", localRevision = 9, importedRevision = 7), plan)
    }

    /** 同修订号但内容不同（两台各改一次）：同样保留本地——只有当前态时无从判断谁对。 */
    @Test
    fun divergentSameRevisionKeepsLocal() {
        val local = listOf(NoteView(id = "n1", title = "A 的版本", bodyMd = "A", currentRevision = 3))
        val plan = NoteMerge.plan(local, imported(title = "B 的版本", bodyMd = "B", revision = 3), now = 5)
        assertTrue(plan is NoteMergePlan.KeptLocal)
        assertEquals(3, (plan as NoteMergePlan.KeptLocal).importedRevision)
    }

    /** 只有 id 与标题相同、正文不同也算改动——正文才是用户写的东西。 */
    @Test
    fun bodyDifferenceCountsAsLocalEdit() {
        val local = listOf(NoteView(id = "n1", title = "桌面标题", bodyMd = "本机补的一段", currentRevision = 8))
        val plan = NoteMerge.plan(local, imported(), now = 5)
        assertTrue(plan is NoteMergePlan.KeptLocal)
    }
}
