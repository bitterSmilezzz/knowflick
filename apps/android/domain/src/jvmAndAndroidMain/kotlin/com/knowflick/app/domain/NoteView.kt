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
 * 只读：P3-5.1 只要求「列表 / 正文 / 块引用跳转」。可编辑（P3-5.2）与离线队列（P3-5.3）
 * 需要修订号的写入协议，尚未落地——所以这里不提供写入口，避免出现「能改一半」的状态。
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

/**
 * 块引用（P1-4 的桌面实现是 `blockReference.ts`）。
 *
 * 语法：`![[笔记 id#块 id]]`（嵌入）与 `[[笔记 id#块 id]]`（引用）。只解析不渲染——
 * 渲染依赖桌面端的 Markdown 管线，安卓这边只负责「点了能跳到对的地方」。
 */
data class BlockReference(
    val noteId: String,
    val blockId: String,
    /** true = 嵌入（展开内容），false = 引用（只给跳转）。 */
    val embed: Boolean,
)

object NoteBlocks {
    // 允许 `!` 前缀；id 段限定为常见字符，避免把正文里的方括号误判成引用。
    private val reference = Regex("""(!?)\[\[([A-Za-z0-9._-]+)#([A-Za-z0-9._-]+)]]""")

    /**
     * 从正文里提取块引用。
     *
     * 不做的事：不改写正文、不展开被引用的内容、不判断目标是否存在。
     * 「目标是否存在」要看当前的笔记集合，那是调用方的事——把判断塞进解析器会让它
     * 依赖外部状态，从而无法单测。
     */
    fun extract(bodyMd: String): List<BlockReference> =
        reference.findAll(bodyMd).map { match ->
            BlockReference(
                noteId = match.groupValues[2],
                blockId = match.groupValues[3],
                embed = match.groupValues[1] == "!",
            )
        }.toList()

    /** 去掉引用语法，留标题给「已失效引用」的占位文案用。 */
    fun stripAll(bodyMd: String): String = reference.replace(bodyMd, "")
}
