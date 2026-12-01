package com.knowflick.app.domain

/**
 * 桌面端笔记的只读契约（P3-5.1）。
 *
 * 为什么单独定义而不是复用 KnowledgeCard：
 * 卡片是「一条可复习的知识」，笔记是「一份可续写的文档」——桌面端已经把它们分成两个模型
 * （[Note] 有 bodyMd / currentRevision / isDeleted，卡片没有）。安卓若把笔记拆成卡片来读，
 * 用户看到的就不再是他写的那篇东西，而是被切碎的学习条目。
 *
 * 字段顺序与桌面的 `src/domain/note.ts` 的 Note 一致；两边字段名相同，才能共用同一份
 * notes.json（ADR-0002 §3 的跨端契约）。
 *
 * 读写：P3-5.1 提供「列表 / 正文 / 块引用跳转」，P3-5.2 起可在本机编辑标题与正文。
 * 写入语义（基修订号校验、只追加不改写）在 [NoteEditing]，落盘在 :shared-data 的 NoteStorage。
 * 这个类型仍是**纯数据**：它不自己保存，也不自己推进修订号——否则同一个语义会出现两份实现。
 *
 * 离线队列与跨端合并（P3-5.3）尚未落地，所以这里没有同步字段。
 */
data class NoteView(
    val id: String,
    val title: String,
    /** Markdown 源码。渲染前请用 NoteMarkdownParser，不要直接当纯文本显示。 */
    val bodyMd: String,
    val notebook: String? = null,
    val tags: List<String> = emptyList(),
    val isPinned: Boolean = false,
    val isFavorite: Boolean = false,
    val archivedAt: Long? = null,
    val sourceMaterialId: String? = null,
    val currentRevision: Long = 1,
    val createdAt: Long = 0,
    val updatedAt: Long = 0,
    val isDeleted: Boolean = false,
    val deletedAt: Long? = null,
    val excludeFromProfile: Boolean = false,
) {
    /** 回收站里的笔记不该出现在列表里，但打开详情时仍要能读到（用户可能想恢复）。 */
    val isLive: Boolean get() = !isDeleted
}

// 块引用的**真实**契约在 NoteReferences.kt / NoteReferenceTargets.kt。
// 这里曾经有一套 `[[noteId#blockId]]` 的自造语法——桌面根本不产出它，
// 对真实导出数据一条都认不出，已删除，避免两套并行。
