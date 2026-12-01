package com.knowflick.app.data

/**
 * 笔记列表的载入结果（P3-5.1 接线）。
 *
 * 为什么把这段从 ViewModel 抽出来：ViewModel 依赖 Android 运行时，难以单测；
 * 而「收哪个文件、空列表怎么报」恰恰是最该被钉住的判断。抽成纯函数后可以脱离设备验证。
 */
data class NoteLoadOutcome(
    /** 解析出的笔记。空表示没读到。 */
    val notes: List<NoteView_import> = emptyList(),
    /** 本次无法解析的条数：必须一路带到界面。 */
    val skipped: Int = 0,
    /** 非空时表示这次载入失败；界面显示它而不是显示空列表。 */
    val error: String? = null,
) {
    val ok: Boolean get() = error == null
}

// 别名让本文件不直接依赖 domain 的类名拼写，读起来更清楚。
typealias NoteView_import = com.knowflick.app.domain.NoteView

object NoteListLoader {
    /**
     * 依据文件内容决定怎么处理。
     *
     * 三条刻意写死的口径：
     * - **不是笔记文件就报错**，而不是显示空列表——空列表会让用户以为「导进来了但没内容」；
     * - 能解出 0 条也如实说，不假装成功；
     * - skipped 计数带出去，静默丢弃是最糟的结果。
     */
    fun load(name: String?, text: String): NoteLoadOutcome {
        if (ImportRouter.detect(text, name) != ImportRouter.Content.NOTES) {
            return NoteLoadOutcome(
                error = "选中的文件不是笔记备份。这里只读桌面端导出的 notes.json；卡片请走「导入笔记」。",
            )
        }
        val decoded = NoteFileIO.decode(text)
        return NoteLoadOutcome(
            notes = decoded.notes,
            skipped = decoded.skipped,
            error = if (decoded.notes.isEmpty()) "这份文件里没有可解析的笔记。" else null,
        )
    }
}
