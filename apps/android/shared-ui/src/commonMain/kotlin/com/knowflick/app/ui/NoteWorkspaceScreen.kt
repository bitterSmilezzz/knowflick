package com.knowflick.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.knowflick.app.domain.NoteSaveOutcome
import com.knowflick.app.domain.NoteView

/**
 * 笔记窗口布局规则（P3-5.4）。
 *
 * 为什么按**可用宽度**分档，而不是按「平板 / 手机」或屏幕方向：
 * 1. 应用没有锁方向（`apps/android/app/src/main/AndroidManifest.xml` 里没有 screenOrientation），
 *    同一台设备分屏、折叠、外接屏都会改变可用宽度，设备类别在这里不是可靠输入；
 * 2. 仓库既有口径也是宽度：桌面工作台的窗格规则按视口宽度判断，
 *    双栏门槛 = 「列表最小宽 + 正文最小宽」（`paneLayout.ts` 的 compactWindowWidth）。
 *    这里沿用同一条加法，只是换成 Compose 的 dp 常量。
 *
 * 阈值取 320 + 360 = 680dp：低于它时正文窗格不足 360dp，Markdown 正文会挤成逐字换行，
 * 不如回到单栏。10 寸平板横屏（约 1280dp）与折叠屏展开（约 700~840dp）都能进双栏；
 * 竖屏平板若同样达到 680dp 也会进双栏——这是宽度规则的必然结果，符合 UI_SPEC
 * 「允许阅读资料与笔记分屏」，不是漏判方向。
 */
object NoteWorkspaceLayout {
    /** 列表窗格宽度：与桌面工作台列表窗格默认宽（`paneLimits` 的 320）同值，视觉上两端一致。 */
    val ListPaneWidth: Dp = 320.dp

    /** 正文窗格最小宽度：低于它宁可单栏。与桌面 `readerMin` 同值。 */
    val ReaderMinWidth: Dp = 360.dp

    /** 双栏门槛 = 两个窗格最小宽之和（与桌面 `compactWindowWidth` 同一算法）。 */
    val TwoPaneMinWidth: Dp = ListPaneWidth + ReaderMinWidth

    fun usesTwoPanes(availableWidth: Dp): Boolean = availableWidth >= TwoPaneMinWidth

    /**
     * 当前列表窗格是否接管系统返回。
     *
     * 双栏且已选中笔记时**不能**接管：那一刻「返回」应当退回列表，
     * 由正文窗格自己处理（[NoteDetailScreen] 的既有语义）；若列表也接管，
     * 一次返回就会把整个笔记工作区关掉，用户失去正在读的那篇。
     */
    fun listHandlesBack(twoPane: Boolean, noteOpen: Boolean): Boolean = !twoPane || !noteOpen
}

/**
 * 笔记工作区（P3-5.4 平板双栏）：窄窗口沿用原来的单栏导航，宽窗口并排显示列表与正文。
 *
 * 为什么在 [NoteListScreen] / [NoteDetailScreen] 外面再包一层，而不是改这两个屏：
 * 它们已经承担读、写、块引用跳转与修订语义（P3-5.1 / P3-5.2），
 * 双栏是**装配方式**的变化，不是屏内行为的变化。把它们按两种排法复用，
 * 编辑与保存路径只有一份，不会出现「平板保存走另一条代码」。
 *
 * 返回键语义仍留在屏内（`PlatformBackHandler` 接缝，见 AGENTS.md）：
 * - 单栏：列表 → 关闭工作区；正文 → 回列表（原行为不变）。
 * - 双栏：正文 → 回列表（清空选中）；无选中时列表 → 关闭工作区。
 */
@Composable
fun NoteWorkspaceScreen(
    notes: List<NoteView>,
    onOpenNote: (NoteView) -> Unit,
    /** 双栏下清空右侧选中，相当于单栏里的「从详情返回列表」。 */
    onBackToList: () -> Unit,
    onClose: () -> Unit,
    onPickFile: () -> Unit,
    /**
     * 导出给桌面（P3-5.3 之前唯一的回传方式）。
     *
     * 默认 null = 不显示按钮：既有渲染用例与窄屏路径都不必改，
     * 也不会在没有实现导出的宿主上摆一个点了没反应的按钮。
     */
    onExportForDesktop: (() -> Unit)? = null,
    /** null = 双栏里右侧还没有选中的笔记；单栏下等同于「停在列表」。 */
    openedNote: NoteView? = null,
    onSave: (suspend (baseRevision: Long, title: String, bodyMd: String) -> NoteSaveOutcome)? = null,
    skippedOnImport: Int = 0,
    importNotice: String? = null,
    pendingDesktopHint: String? = null,
    /** 同步面板（P3-5.3）。宿主没接时为 null，界面不显示这一块。 */
    syncPanel: (@Composable () -> Unit)? = null,
    /** 冲突面板（P3-5.3）；与 [syncPanel] 同一做法，本体在宿主里。 */
    conflictPanel: (@Composable () -> Unit)? = null,
    /** 把当前打开的笔记删进回收站；为 null 时详情页不显示删除按钮。 */
    onDeleteNote: (suspend () -> String?)? = null,
    /** 从回收站恢复某一篇；为 null 时回收站里不显示恢复按钮。 */
    onRestoreNote: ((NoteView) -> Unit)? = null,
) {
    BoxWithConstraints(
        modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background),
    ) {
        // 用可用宽度而不是设备类别：分屏与折叠都会改变它，且不需要 Activity 上下文。
        val twoPane = NoteWorkspaceLayout.usesTwoPanes(maxWidth)
        if (!twoPane) {
            // 窄窗口：原样保留「先列表、后详情」的两屏导航。
            if (openedNote != null) {
                // 显式声明类型：写成 `as suspend () -> String?` 强转时 lambda 会先被推断成
                // 普通 Function0，运行期 ClassCastException——编译期看不出来。
                val restoreOpened: (suspend () -> String?)? = onRestoreNote?.let { restore ->
                    { restore(openedNote); null }
                }
                NoteDetailScreen(
                    note = openedNote,
                    allNotes = notes,
                    onOpenNote = onOpenNote,
                    onClose = onBackToList,
                    onSave = onSave,
                    onDelete = onDeleteNote,
                    onRestore = restoreOpened,
                )
            } else {
                NoteListScreen(
                    notes = notes,
                    skippedOnImport = skippedOnImport,
                    importNotice = importNotice,
                    pendingDesktopHint = pendingDesktopHint,
                    onOpen = onOpenNote,
                    onRestoreNote = onRestoreNote,
                    onPickFile = onPickFile,
                onExportForDesktop = onExportForDesktop,
                    onClose = onClose,
                    syncPanel = syncPanel,
                    conflictPanel = conflictPanel,
                )
            }
            return@BoxWithConstraints
        }

        Row(modifier = Modifier.fillMaxSize()) {
            NoteListScreen(
                notes = notes,
                skippedOnImport = skippedOnImport,
                importNotice = importNotice,
                pendingDesktopHint = pendingDesktopHint,
                onOpen = onOpenNote,
                    onRestoreNote = onRestoreNote,
                onPickFile = onPickFile,
                onClose = onClose,
                // 左栏高亮当前打开的那篇：双栏里「选中的是哪篇」不能只靠右栏标题猜。
                selectedNoteId = openedNote?.id,
                backEnabled = NoteWorkspaceLayout.listHandlesBack(twoPane = true, noteOpen = openedNote != null),
                modifier = Modifier.width(NoteWorkspaceLayout.ListPaneWidth),
                syncPanel = syncPanel,
                    conflictPanel = conflictPanel,
            )
            // 分隔线用 1dp 的 Box：左栏与右栏各自带内边距，再加 divider 组件会多一层缩进。
            Box(
                modifier = Modifier
                    .fillMaxHeight()
                    .width(1.dp)
                    .background(MaterialTheme.colorScheme.outlineVariant),
            )
            if (openedNote != null) {
                val restoreOpened: (suspend () -> String?)? = onRestoreNote?.let { restore ->
                    { restore(openedNote); null }
                }
                NoteDetailScreen(
                    note = openedNote,
                    allNotes = notes,
                    onOpenNote = onOpenNote,
                    onClose = onBackToList,
                    onSave = onSave,
                    onDelete = onDeleteNote,
                    onRestore = restoreOpened,
                    modifier = Modifier.weight(1f),
                )
            } else {
                EmptyNoteReaderPane(modifier = Modifier.weight(1f))
            }
        }
    }
}

/**
 * 双栏右侧的空态。
 *
 * 必须说清「正文去哪了」：没有这篇提示时，宽屏用户看到左边列表、右边一片空白，
 * 会以为正文没加载出来。
 */
@Composable
private fun EmptyNoteReaderPane(modifier: Modifier = Modifier) {
    Column(
        modifier = modifier.padding(24.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            "没有打开的笔记",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            "在左侧点一篇，正文会显示在这里；改动仍按修订保存。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 6.dp),
        )
    }
}
