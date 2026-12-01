package com.knowflick.app.domain

/**
 * 笔记列表的筛选与排序（P3-5.1）。
 *
 * 放在 :domain 而不是 :shared-data，因为这是**显示规则**而不是存储逻辑：
 * 界面只依赖领域规则，不该为了排个序去依赖具体存储层。
 * 规则与桌面端一致：主列表排除回收站与归档、置顶优先、其余按更新时间倒序。
 */
object NoteList {
    /** 主列表：只看未删除、未归档的。 */
    fun visible(notes: List<NoteView>): List<NoteView> =
        notes.filter { it.isLive && it.archivedAt == null }
            .sortedWith(compareByDescending<NoteView> { it.isPinned }.thenByDescending { it.updatedAt })

    /** 回收站里的：能看见、能恢复，但不参与正常浏览。 */
    fun trashed(notes: List<NoteView>): List<NoteView> =
        notes.filter { !it.isLive }.sortedByDescending { it.deletedAt ?: 0 }
}
