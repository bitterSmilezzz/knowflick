package com.knowflick.app.domain

/**
 * 导入 notes.json 时对「本地已有同 id 笔记」的处置（P3-5.2）。
 *
 * 为什么不能直接覆盖：用户在安卓上改过这篇之后，再导入一次桌面导出（或重复导入同一个文件），
 * 若按文件内容覆盖，本地刚写的字就没了——而用户看到的只是「导入完成」。
 * 所以这里的口径是**本地优先**：
 *
 * | 情况 | 处置 | 理由 |
 * | --- | --- | --- |
 * | 本地没有这个 id | 插入 | 正常的新笔记 |
 * | 本地有，内容逐字相同 | 什么都不做 | 重复导入不该产生第二篇，也不该多一条修订 |
 * | 本地有，内容不同 | **保留本地**，计数上报 | 覆盖等于丢用户的字；合并是 P3-5.3 的事 |
 *
 * 「修订号更大就覆盖」看起来更聪明，但那要求知道对方的历史；只有当前态时无法判断
 * 「本地 3 / 文件 5」是「文件更新」还是「两台各改了两次」。P3-5.3 的合并规则统一处理它，
 * 这里不猜。
 */

/** 单条导入的判断结果。 */
sealed interface NoteMergePlan {
    /** 本地没有：插入，并落一条**基线修订行**（沿用文件里的修订号）。 */
    data class Insert(val note: NoteView, val baseline: NoteRevision) : NoteMergePlan

    /** 本地已有且内容逐字相同：不写。 */
    data object Unchanged : NoteMergePlan

    /** 本地已有且内容不同：保留本地，把两边的修订号带出去供界面说明。 */
    data class KeptLocal(
        val noteId: String,
        val localRevision: Long,
        val importedRevision: Long,
    ) : NoteMergePlan
}

object NoteMerge {
    /**
     * 决定一条导入笔记怎么处置。
     *
     * @param local 本地**当前**全部笔记（含回收站）。调用方在同一批导入里要逐条累积，
     *   否则同一份文件里重复的 id 会被插入两次。
     */
    fun plan(local: List<NoteView>, imported: NoteView, now: Long): NoteMergePlan {
        val existing = local.firstOrNull { it.id == imported.id }
            ?: return insert(imported, now)
        if (existing.title == imported.title && existing.bodyMd == imported.bodyMd) {
            return NoteMergePlan.Unchanged
        }
        return NoteMergePlan.KeptLocal(
            noteId = existing.id,
            localRevision = existing.currentRevision,
            importedRevision = imported.currentRevision,
        )
    }

    /**
     * 插入用的当前态 + 基线修订。
     *
     * 修订号**原样保留**文件里的值（`currentRevision`），只把非法值（< 1）归一到 1：
     * 用户从桌面带来的「第 7 版」在安卓上仍然是第 7 版，下一次编辑是第 8 版。
     *
     * 基线修订行不是伪造历史：它记录的就是「导入那一刻这篇笔记的内容」，
     * 且修订号与 `currentRevision` 对齐——否则会出现「当前修订 7，历史里一条都没有」，
     * 之后第一次编辑追加第 8 版时，前 7 版永远读不到。
     */
    private fun insert(imported: NoteView, now: Long): NoteMergePlan {
        val revision = if (imported.currentRevision < 1) 1L else imported.currentRevision
        val note = imported.copy(currentRevision = revision)
        return NoteMergePlan.Insert(
            note = note,
            baseline = NoteRevision(
                noteId = note.id,
                revision = revision,
                title = note.title,
                bodyMd = note.bodyMd,
                savedAt = now,
            ),
        )
    }
}
