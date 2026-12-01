package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 块引用跳转（P3-5.1）。
 *
 * 三种状态必须分清：能跳、目标在回收站、目标不存在。
 * 后两种给用户的下一步不同（恢复 vs 去找那份导出），合成一句「打不开」等于没说。
 */
class NoteReferenceTargetsTest {
    private val live = NoteView(id = "n2", title = "活着的", bodyMd = "")
    private val trashed = NoteView(id = "n3", title = "回收站里的", bodyMd = "", isDeleted = true, deletedAt = 10)

    @Test
    fun resolvesToLiveNote() {
        val jump = NoteReferenceTargets.resolve(BlockReference("n2", "b7", embed = false), listOf(live, trashed))
        assertTrue(jump.canJump)
        assertNotNull(jump.target)
        assertEquals("n2", jump.target!!.id)
        assertNull(jump.reason)
    }

    /** 回收站里的不给跳：点进去看到一篇已删除的东西会让人困惑，但要说明原因。 */
    @Test
    fun refusesTrashedTargetWithReason() {
        val jump = NoteReferenceTargets.resolve(BlockReference("n3", "b8", embed = true), listOf(live, trashed))
        assertFalse(jump.canJump)
        assertNull(jump.target)
        assertNotNull(jump.reason)
        assertTrue(jump.reason!!.contains("回收站"), "应说明在回收站")
    }

    /** 目标不存在：原因要与「在回收站」不同，用户下一步不一样。 */
    @Test
    fun refusesMissingTargetWithDifferentReason() {
        val jump = NoteReferenceTargets.resolve(BlockReference("n9", "b9", embed = false), listOf(live, trashed))
        assertFalse(jump.canJump)
        assertNotNull(jump.reason)
        assertFalse(jump.reason!!.contains("回收站"), "不存在的目标不该说成回收站")
    }

    /** 批量解析要保留顺序与条数：正文里有几条引用就列几条，漏掉等于假装用户没写过。 */
    @Test
    fun resolveAllKeepsEveryReference() {
        val body = "[[n2#b1]] 与 [[n9#b2]] 与 ![[n3#b3]]"
        val jumps = NoteReferenceTargets.resolveAll(body, listOf(live, trashed))
        assertEquals(3, jumps.size)
        assertTrue(jumps[0].canJump)
        assertFalse(jumps[1].canJump)
        assertFalse(jumps[2].canJump)
        // 嵌入标记要保留下来，界面据它区分显示。
        assertTrue(jumps[2].reference.embed)
    }

    @Test
    fun noReferencesYieldsEmpty() {
        assertEquals(0, NoteReferenceTargets.resolveAll("没有引用的正文", listOf(live)).size)
    }
}
