package com.knowflick.app.domain

/**
 * 笔记的本地修订语义（P3-5.2）。
 *
 * 契约来源是 [docs/NOTES_MODEL.md](../../../../../../../docs/NOTES_MODEL.md)「修订语义」一节，
 * 与桌面端 `note_upsert` 同一套口径——两端必须能对同一份笔记给出同样的修订号，
 * 否则同步（P3-5.3）时会出现「同一版内容两个修订号」。
 *
 * 这里只放**纯判断**：给定当前态、基修订号与新内容，决定「追加一版 / 什么都不做 / 拒绝」。
 * 真正的落盘在 :shared-data 的 NoteStorage——判断与 IO 分开，才能在无设备的机器上钉住语义。
 */

/** 一条修订（append-only）。字段名与桌面 `note_revisions` 表一致。 */
data class NoteRevision(
    val noteId: String,
    val revision: Long,
    val title: String,
    val bodyMd: String,
    val savedAt: Long,
)

/** 一次保存的判断结果。 */
sealed interface NoteEditPlan {
    /** 内容有变化：新当前态 + 要追加的那一版。两者必须**同一个原子提交**落盘。 */
    data class Append(val note: NoteView, val revision: NoteRevision) : NoteEditPlan

    /**
     * 内容一个字都没变：不追加修订、不写盘。
     *
     * 为什么单独一档而不是「照样存一次」：修订历史是用户回退的依据，
     * 每按一次保存就多一版相同内容，历史会变成噪音，修订号也不再表示「改过几次」。
     */
    /** 内容一个字都没变：不追加修订、不写盘。
     *
     * 为什么单独一档而不是「照样存一次」：修订历史是用户回退的依据，
     * 每按一次保存就多一版相同内容，历史会变成噪音，修订号也不再表示「改过几次」。
     *
     * 顺带指出一处**两端不一致**：桌面 `upsertNote` 内容没变也会把 updatedAt 改成 now，
     * 表现是「打开笔记再按保存，它就跳到列表顶部」（列表按 updatedAt 排序）。
     * 安卓这版不跟随那个行为——用户没改内容，不该改变他看到的顺序。
     * 合并规则统一前不要假设两端逐字一致；这条已记进 P3 规格。
     */
    data object Unchanged : NoteEditPlan

    /** 基修订号与当前修订号不一致：旧草稿，拒绝。 */
    data class Conflict(val currentRevision: Long) : NoteEditPlan
}

/** 保存结果（带 IO 失败）。界面按它决定「退出编辑 / 提示冲突 / 保留草稿」。 */
sealed interface NoteSaveOutcome {
    /** 已落盘。note 是落盘后的当前态（修订号已推进）。 */
    data class Saved(val note: NoteView) : NoteSaveOutcome

    /** 内容没有变化，未写盘。 */
    data object Unchanged : NoteSaveOutcome

    /** 旧草稿：当前修订已经不是提交时的基线。 */
    data class Conflict(val currentRevision: Long) : NoteSaveOutcome

    /** 写盘失败（磁盘满、文件损坏等）。**草稿不能丢**，界面要保留编辑态。 */
    data class Failed(val message: String) : NoteSaveOutcome

    /** 本地已经没有这篇笔记（被别处删了/换了库）。 */
    data class Missing(val noteId: String) : NoteSaveOutcome
}

object NoteEditing {
    /**
     * 判断一次保存该怎么落。
     *
     * 三条写死的口径（与桌面一致）：
     * - **基修订号必须等于当前修订号**，否则拒绝并带回当前值——旧草稿（另一窗口、另一设备、
     *   同步回来的）都走这条防线，绝不静默覆盖；
     * - **只有 title / bodyMd 变化才追加修订**；两者都没变就返回 [NoteEditPlan.Unchanged]；
     * - 修订号从当前值 +1，**永不回退、不复用**；新建笔记（currentRevision = 0）得到 1。
     */
    fun plan(
        current: NoteView,
        baseRevision: Long,
        title: String,
        bodyMd: String,
        now: Long,
    ): NoteEditPlan {
        if (baseRevision != current.currentRevision) {
            return NoteEditPlan.Conflict(current.currentRevision)
        }
        if (title == current.title && bodyMd == current.bodyMd) {
            return NoteEditPlan.Unchanged
        }
        val nextRevision = current.currentRevision + 1
        val next = current.copy(
            title = title,
            bodyMd = bodyMd,
            currentRevision = nextRevision,
            updatedAt = now,
        )
        return NoteEditPlan.Append(
            note = next,
            revision = NoteRevision(
                noteId = current.id,
                revision = nextRevision,
                title = title,
                bodyMd = bodyMd,
                savedAt = now,
            ),
        )
    }

    /** 冲突文案与桌面同一句（`NoteConflictError`）：用户在两处看到的是同一件事。 */
    fun conflictMessage(currentRevision: Long): String =
        "内容已在别处更新（当前修订 " + currentRevision + "），你的改动没有保存。"
}
