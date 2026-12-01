package com.knowflick.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.knowflick.app.domain.NoteList
import com.knowflick.app.domain.NoteView
import com.knowflick.app.ui.common.PlatformBackHandler

/**
 * 笔记列表（P3-5.1 的「看得见」）。
 *
 * 为什么单独一屏而不是塞进卡片列表：笔记与卡片是两个模型（一篇可续写的文档 vs
 * 一条可复习的知识）。混在一处，用户分不清「我写的那篇东西」去哪了。
 *
 * 读与写都从这一屏进：列表里点一篇进详情（P3-5.1），详情里可编辑并保存（P3-5.2）。
 * 导入的笔记落在本机，所以「打开笔记」不再等于「再选一次文件」。
 *
 * 数据由宿主注入（与其它页面同一模式）：这一屏不读库、不读文件，只负责显示。
 *
 * 宽窗口下这一屏只占左栏（P3-5.4）：[modifier] 由 [NoteWorkspaceScreen] 给出固定窗格宽，
 * [selectedNoteId] 标出右栏正在显示的那篇，[backEnabled] 让返回语义归右栏——
 * 三处默认值都保持单栏行为不变。
 */
@Composable
fun NoteListScreen(
    notes: List<NoteView>,
    onOpen: (NoteView) -> Unit,
    onPickFile: () -> Unit,
    onClose: () -> Unit,
    /** 导入时被跳过的条数：读不出来时必须说清「丢了什么」，不能静默。 */
    skippedOnImport: Int = 0,
    /** 上一次导入的回执（新导入 / 保留本地 / 已在本地各多少篇）。 */
    importNotice: String? = null,
    /** 双栏里正在右栏显示的那篇；单栏没有「同时显示」的场景，保持 null。 */
    selectedNoteId: String? = null,
    /**
     * 本屏是否接管系统返回。
     *
     * 默认 true（单栏行为）。双栏且已选中笔记时由 [NoteWorkspaceScreen] 置 false：
     * 那一刻返回应当退回列表，而不是把整个笔记工作区关掉。
     */
    backEnabled: Boolean = true,
    modifier: Modifier = Modifier,
    /** 导出给桌面；为 null 时不显示按钮（宿主没实现导出时不该摆一个点不动的按钮）。 */
    onExportForDesktop: (() -> Unit)? = null,
    pendingDesktopHint: String? = null,
    /** 同步面板（P3-5.3）；宿主没接时为 null，界面不显示这一块。 */
    syncPanel: (@Composable () -> Unit)? = null,
    /**
     * 冲突面板（P3-5.3）。
     *
     * 与 [syncPanel] 同一做法：面板本体在宿主里（`:app` 才拿得到冲突存储），
     * `shared-ui` 只提供一个位置。这样 `shared-ui` 不必依赖 `:shared-data`，
     * 分层不被一个展示插槽打破。
     */
    conflictPanel: (@Composable () -> Unit)? = null,
    /**
     * 从回收站恢复一篇；为 null 时回收站里的「恢复」按钮不显示。
     *
     * 删除入口在 [NoteDetailScreen]（删的是「当前打开的那篇」）；
     * 恢复入口在这一屏，因为回收站里的笔记未必打得开详情。
     */
    onRestoreNote: ((NoteView) -> Unit)? = null,
) {
    // 返回键在本屏内部处理，不外移到宿主（本仓踩过「返回语义拆在两个文件里」的坑）。
    PlatformBackHandler(enabled = backEnabled) { onClose() }
    val visible = NoteList.visible(notes)
    val trashed = NoteList.trashed(notes)
    // 回收站是**另一个视图**，不是过滤器：里面的条目不该进主列表的排序与计数。
    var showTrash by remember { mutableStateOf(false) }
    Column(modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).padding(16.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("笔记", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            IconButton(onClick = onClose) {
                Icon(Icons.Filled.Close, contentDescription = "关闭笔记列表")
            }
        }
        Text(
            "导入的笔记保存在本机，点开就能改标题与正文；每次保存新增一版修订。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        pendingDesktopHint?.let { message ->
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(top = 4.dp),
            )
        }
        importNotice?.let { message ->
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 4.dp),
            )
        }
        if (skippedOnImport > 0) {
            // 跳过条数必须显示：静默丢弃会让用户以为「全都导进来了」。
            Text(
                "本次导入有 " + skippedOnImport + " 条无法解析，已跳过。",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
        }
        OutlinedButton(onClick = onPickFile, modifier = Modifier.padding(vertical = 8.dp)) {
            Text("选择 notes.json")
        }
        // 导出入口：没有它，安卓上写的内容回不到桌面——只读 notes.json、从不写回，
        // 用户的笔记等于进了孤岛。只在宿主提供了导出实现时显示。
        onExportForDesktop?.let { export ->
            OutlinedButton(onClick = export, modifier = Modifier.padding(start = 8.dp, top = 8.dp, bottom = 8.dp)) {
                Text("导出给桌面")
            }
        }
        // 同步面板（P3-5.3）：宿主没接时不显示这一块。
        syncPanel?.let { panel ->
            Column(modifier = Modifier.padding(top = 12.dp)) { panel() }
        }        // 冲突面板：有待处理冲突时才由宿主给出内容，宿主没接时整块不显示。
        conflictPanel?.let { panel ->
            Column(modifier = Modifier.padding(top = 12.dp)) { panel() }
        }
        // 回收站入口：条数写在按钮里，用户不必进去才知道有没有东西可恢复。
        OutlinedButton(
            onClick = { showTrash = !showTrash },
            enabled = showTrash || trashed.isNotEmpty(),
            modifier = Modifier.padding(vertical = 8.dp),
        ) {
            Text(
                if (showTrash) {
                    "返回笔记列表"
                } else {
                    "回收站（" + trashed.size.toString() + "）"
                },
            )
        }
        if (showTrash) {
            if (trashed.isEmpty()) {
                Text(
                    "回收站是空的。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 12.dp),
                )
                return@Column
            }
            Text(
                "这些笔记已被删除；恢复后会重新出现在列表里，删除标记会在下次同步时撤销。",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(bottom = 4.dp),
            )
            LazyColumn(modifier = Modifier.fillMaxSize()) {
                items(trashed, key = { it.id }) { note ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 4.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant)
                            .padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                note.title,
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                "删除时间 " + note.deletedAt.toString(),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        onRestoreNote?.let { restore ->
                            OutlinedButton(onClick = { restore(note) }) { Text("恢复") }
                        }
                    }
                }
            }
            return@Column
        }
        if (visible.isEmpty()) {
            Text(
                "还没有笔记。选择桌面端导出的 notes.json，导入后会保存在本机，可以继续编辑。",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 12.dp),
            )
            return@Column
        }
        Text(
            visible.size.toString() + " 篇（不含回收站与归档）",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(top = 8.dp, bottom = 4.dp),
        )
        LazyColumn(modifier = Modifier.fillMaxSize()) {
            items(visible, key = { it.id }) { note ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 4.dp)
                        .clip(RoundedCornerShape(12.dp))
                        // 选中项用容器色区分：双栏里左栏必须看得出右栏是哪一篇。
                        .background(
                            if (note.id == selectedNoteId) {
                                MaterialTheme.colorScheme.secondaryContainer
                            } else {
                                MaterialTheme.colorScheme.surfaceVariant
                            },
                        )
                        .clickable { onOpen(note) }
                        .padding(12.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        if (note.isPinned) {
                            Text("[置顶] ", style = MaterialTheme.typography.bodySmall)
                        }
                        Text(
                            note.title,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    // 预览只取正文首个非空行：列表里塞整篇正文既慢也读不清。
                    val preview = note.bodyMd.lineSequence().firstOrNull { it.isNotBlank() } ?: ""
                    if (preview.isNotEmpty()) {
                        Text(
                            preview,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(top = 4.dp),
                        )
                    }
                    if (note.tags.isNotEmpty()) {
                        Text(
                            note.tags.joinToString(" · "),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.primary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(top = 4.dp),
                        )
                    }
                }
            }
        }
    }
}