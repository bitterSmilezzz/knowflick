package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 引用目标三态（P3-5.1）：ok / modified / missing，与桌面 blockReference.ts 同口径。
 *
 * 早先只有「能跳 / 回收站 / 不存在」，把「源块被删」与「源块被改」混成一条——
 * 而这两者给用户的下一步不同：改写可以重绑，删除只能看摘录快照。
 */
class NoteReferenceTargetsTest {
    private fun ref(noteId: String, excerpt: String, bfp: String? = null, embed: Boolean = false) =
        NoteReference(
            noteId = noteId,
            title = "源笔记",
            excerpt = excerpt,
            kind = ReferenceKind.NOTE,
            fingerprint = null,
            blockFingerprint = bfp,
            embed = embed,
        )

    @Test
    fun resolvesOkWhenBlockFingerprintMatches() {
        val body = "这是原来的结论。"
        val notes = listOf(NoteView(id = "n1", title = "源", bodyMd = body))
        val jump = NoteReferenceTargets.resolve(ref("n1", "这是原来的结论。", BlockIdentity.blockFingerprint(body)), notes)
        assertEquals(NoteReferenceTargets.Status.OK, jump.status)
        assertTrue(jump.canJump)
        assertNull(jump.reason)
    }

 /** 源块被改写（覆盖率过半）应判 MODIFIED 并可重绑；不是「失效」。 */
    @Test
    fun marksModifiedWhenBlockRewritten() {
        val body = "这是原来的结论，只是多了半句。"
        val notes = listOf(NoteView(id = "n1", title = "源", bodyMd = body))
        // 用一个真实存在但已不匹配的指纹，逼出走覆盖率路径。
        val stale = BlockIdentity.blockFingerprint("原来的旧内容")
        val jump = NoteReferenceTargets.resolve(ref("n1", "这是原来的结论", stale), notes)
        assertEquals(NoteReferenceTargets.Status.MODIFIED, jump.status)
        assertTrue(jump.canJump, "改写仍可打开与重绑")
    }

    /** 源块被删除应判 MISSING，并说清「只能看摘录」。 */
    @Test
    fun marksMissingWhenBlockDeleted() {
        val body = "完全无关的另一段内容。"
        val notes = listOf(NoteView(id = "n1", title = "源", bodyMd = body))
        val stale = BlockIdentity.blockFingerprint("被删掉的那段")
        val jump = NoteReferenceTargets.resolve(ref("n1", "被删掉的那段原文", stale), notes)
        assertEquals(NoteReferenceTargets.Status.MISSING, jump.status)
        assertNotNull(jump.reason)
    }

    /** 目标笔记不在导出里：MISSING 且不可跳。 */
    @Test
    fun marksMissingWhenNoteAbsent() {
        val jump = NoteReferenceTargets.resolve(ref("n9", "摘录"), emptyList())
        assertEquals(NoteReferenceTargets.Status.MISSING, jump.status)
        assertFalse(jump.canJump)
    }

    /** 目标在回收站：同样不可跳，原因要说清是回收站。 */
    @Test
    fun refusesTrashedTarget() {
        val notes = listOf(NoteView(id = "n2", title = "回收站", bodyMd = "", isDeleted = true, deletedAt = 10))
        val jump = NoteReferenceTargets.resolve(ref("n2", "摘录"), notes)
        assertFalse(jump.canJump)
        assertTrue(jump.reason!!.contains("回收站"))
    }

    /** 整篇引用（无 bfp）：能跳到笔记即 OK，与桌面 referenceStatus 同口径。 */
    @Test
    fun wholeNoteReferenceIsOkWhenTargetLive() {
        val notes = listOf(NoteView(id = "n1", title = "源", bodyMd = "内容"))
        val jump = NoteReferenceTargets.resolve(ref("n1", "摘录"), notes)
        assertEquals(NoteReferenceTargets.Status.OK, jump.status)
        assertTrue(jump.canJump)
    }
}