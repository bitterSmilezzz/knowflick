package com.knowflick.app.domain

/**
 * 块引用的跳转目标解析（P3-5.1 的「块引用跳转」）。
 *
 * 与 NoteBlocks.extract 的分工：那边只解析语法，这边判断「点了能去哪」。
 * 抽成纯函数是为了可单测——目标不存在时该显示「已失效」还是什么都不显示，
 * 是一个会被写错、且用户一眼能看出不对的判断。
 */
object NoteReferenceTargets {
    /**
     * 一条引用的可跳转状态。
     *
     * - [target] 非空表示可以跳过去；
     * - [reason] 说明为什么跳不了（空表示能跳）。
     *
     * 为什么不返回 null 表示「跳不了」：界面需要区分「没这条笔记」与
     * 「那条笔记在回收站」——两者给用户的下一步不同。
     */
    data class Jump(
        val reference: BlockReference,
        val target: NoteView?,
        val reason: String?,
    ) {
        val canJump: Boolean get() = target != null
    }

    /**
     * 解析一条引用。
     *
     * 三种结果：
     * - 能跳：目标存在且活着；
     * - 目标在回收站：不给跳（用户点进去看到一篇已删除的东西会困惑），说明原因；
     * - 目标不存在：说明原因。
     */
    fun resolve(reference: BlockReference, notes: List<NoteView>): Jump {
        val target = notes.firstOrNull { it.id == reference.noteId }
            ?: return Jump(reference, null, "这篇笔记不在这份导出里（可能已被删除，或根本没同步过来）")
        if (!target.isLive) {
            return Jump(reference, null, "这篇笔记在回收站里，先恢复才能打开")
        }
        return Jump(reference, target, null)
    }

    /** 批量解析，供详情页一次算完列表。 */
    fun resolveAll(bodyMd: String, notes: List<NoteView>): List<Jump> =
        NoteBlocks.extract(bodyMd).map { resolve(it, notes) }
}
