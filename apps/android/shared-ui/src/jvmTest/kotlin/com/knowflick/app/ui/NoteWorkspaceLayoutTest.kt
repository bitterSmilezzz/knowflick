package com.knowflick.app.ui

import androidx.compose.ui.unit.dp
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * 笔记工作区的分档规则（P3-5.4）。
 *
 * 这些用例守的是**门槛本身**而不是渲染：门槛一旦漂移，
 * 宽屏用户在 700dp 折叠屏上会看到一条被挤成逐字换行的正文，
 * 而这种问题在手机测试机上永远暴露不出来。
 */
class NoteWorkspaceLayoutTest {

    /**
     * 门槛是「列表窗格 + 正文最小宽」，与桌面 `paneLayout.ts` 的 compactWindowWidth 同一算法。
     * 数字写死是故意的：改窗格宽度就必须同时接受这里报红。
     */
    @Test
    fun twoPaneThresholdIsTheSumOfBothPaneMinimums() {
        assertEquals(320.dp, NoteWorkspaceLayout.ListPaneWidth)
        assertEquals(360.dp, NoteWorkspaceLayout.ReaderMinWidth)
        assertEquals(680.dp, NoteWorkspaceLayout.TwoPaneMinWidth)
        assertEquals(
            NoteWorkspaceLayout.ListPaneWidth + NoteWorkspaceLayout.ReaderMinWidth,
            NoteWorkspaceLayout.TwoPaneMinWidth,
        )
    }

    /** 门槛以下单栏（手机竖屏、分屏一半），门槛及以上双栏。 */
    @Test
    fun twoPanesOnlyWhenTheThresholdIsMet() {
        assertFalse(NoteWorkspaceLayout.usesTwoPanes(360.dp))
        assertFalse(NoteWorkspaceLayout.usesTwoPanes(NoteWorkspaceLayout.TwoPaneMinWidth - 1.dp))
        assertTrue(NoteWorkspaceLayout.usesTwoPanes(NoteWorkspaceLayout.TwoPaneMinWidth))
        assertTrue(NoteWorkspaceLayout.usesTwoPanes(1024.dp))
    }

    /**
     * 返回归属：双栏里已经选中笔记时，列表**不能**再接返回键。
     * 否则一次返回会把整个笔记工作区关掉，而不是退回列表。
     */
    @Test
    fun listYieldsSystemBackToTheReaderPaneWhenNoteIsOpen() {
        assertTrue(NoteWorkspaceLayout.listHandlesBack(twoPane = false, noteOpen = false))
        assertTrue(NoteWorkspaceLayout.listHandlesBack(twoPane = false, noteOpen = true))
        assertTrue(NoteWorkspaceLayout.listHandlesBack(twoPane = true, noteOpen = false))
        assertFalse(NoteWorkspaceLayout.listHandlesBack(twoPane = true, noteOpen = true))
    }
}
