package com.knowflick.app.domain

/**
 * 引用的可跳转状态（P3-5.1）。
 *
 * 与 NoteReferences.extract 的分工：那边解析桌面真实写下的两行引用块，
 * 这边判断「点了能去哪、源块还在不在」。
 *
 * 对齐桌面 blockReference.ts 的三态：ok / modified / missing。
 * 早先只有「能跳 / 回收站 / 不存在」，把「源块被删」与「源块被改」混成一条——
 * 而这两者给用户的下一步不同：改写可以重绑，删除只能看摘录快照。
 */
object NoteReferenceTargets {
    enum class Status {
        /** 源还在，块指纹对得上。 */
        OK,
        /** 源还在但块被改过：可以重绑到新块。 */
        MODIFIED,
        /** 源块被删，或源笔记本身不在了。 */
        MISSING,
    }

    data class Jump(
        val reference: NoteReference,
        val target: NoteView?,
        val status: Status,
        /** 说明为什么跳不了 / 为什么不算有效（OK 时为空）。 */
        val reason: String?,
    ) {
        /** 只有 OK 与 MODIFIED 能打开目标笔记；MISSING 时目标可能压根不在。 */
        val canJump: Boolean get() = target != null && status != Status.MISSING
    }

    /**
     * 解析一条引用的状态。
     *
     * 顺序对齐桌面 resolveBlockReference：先按块指纹精确找；找不到再按摘录覆盖率，
     * 过半还在就判「被改写」，否则「被删除」。
     */
    fun resolve(reference: NoteReference, notes: List<NoteView>): Jump {
        val target = notes.firstOrNull { it.id == reference.noteId }
        if (target == null) {
            return Jump(reference, null, Status.MISSING, "这篇笔记不在这份导出里（可能已被删除，或根本没同步过来）")
        }
        if (!target.isLive) {
            return Jump(reference, null, Status.MISSING, "这篇笔记在回收站里，先恢复才能打开")
        }
        val bfp = reference.blockFingerprint
        if (bfp == null) {
            // 整篇引用没有块指纹：能跳到笔记就算 OK（桌面 referenceStatus 同口径）。
            return Jump(reference, target, Status.OK, null)
        }
        val blocks = BlockIdentity.sliceBlocks(target.bodyMd)
        if (blocks.isEmpty()) {
            return Jump(reference, target, Status.MISSING, "目标笔记正文为空，找不到被引用的那一块")
        }
        val exact = blocks.filter { BlockIdentity.blockFingerprint(it.content) == bfp }
        if (exact.size == 1) return Jump(reference, target, Status.OK, null)
        if (exact.size > 1) {
            // 同指纹出现多次：定位有歧义，交给用户选，不猜。
            return Jump(reference, target, Status.MODIFIED, "目标笔记里有多块内容相同（" + exact.size.toString() + " 处），无法确定是哪一块")
        }
        val best = blocks.map { BlockIdentity.excerptCoverage(reference.excerpt, it.content) }.maxOrNull() ?: 0.0
        return if (best >= BlockIdentity.REBIND_MIN_SCORE) {
            Jump(reference, target, Status.MODIFIED, "源块已被改写，内容还能认出（相似度 " + (best * 100).toInt().toString() + "%），可重绑到新块")
        } else {
            Jump(reference, target, Status.MISSING, "源块已被删除，只能看引用时的摘录")
        }
    }

    /** 批量解析，供详情页一次算完列表。 */
    fun resolveAll(bodyMd: String, notes: List<NoteView>): List<Jump> =
        NoteReferences.extract(bodyMd).map { resolve(it, notes) }
}