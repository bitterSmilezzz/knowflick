package com.knowflick.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.knowflick.app.domain.NoteEditing
import com.knowflick.app.domain.NoteReferenceTargets
import com.knowflick.app.domain.NoteSaveOutcome
import com.knowflick.app.domain.NoteView
import com.knowflick.app.ui.common.MarkdownText
import com.knowflick.app.ui.common.PlatformBackHandler
import kotlinx.coroutines.launch

/**
 * 笔记详情（P3-5.1 的「正文 / 块引用跳转」+ P3-5.2 的「编辑与修订」）。
 *
 * 编辑入口就在这一屏：点「编辑」把标题与正文换成输入框，保存走宿主注入的 [onSave]。
 * 为什么保存是 **suspend 且返回结果**而不是一个 fire-and-forget 回调：
 * 保存要么推进修订、要么被冲突拒绝、要么写盘失败——三种结局界面处置不同
 * （退出编辑 / 保留草稿并提示）。没有返回值就只能乐观地当作成功，
 * 用户会在「其实没保存」的情况下看到编辑框关掉。
 *
 * [onSave] 为 null 时这一屏是只读的（桌面骨架与渲染测试仍按旧签名调用）。
 *
 * 修订号显示在标题下方：用户能看见「现在是第几版」，才敢相信历史里有东西可退。
 *
 * 宽窗口下这一屏只占右栏（P3-5.4），[modifier] 由 [NoteWorkspaceScreen] 给出剩余宽度；
 * 屏内行为（编辑、保存、块引用跳转）两种排法共用同一份代码。
 */
@Composable
fun NoteDetailScreen(
    note: NoteView,
    allNotes: List<NoteView>,
    onOpenNote: (NoteView) -> Unit,
    onClose: () -> Unit,
    onSave: (suspend (baseRevision: Long, title: String, bodyMd: String) -> NoteSaveOutcome)? = null,
    /**
     * 把这篇删进回收站；返回 null 表示成功，否则是可展示的失败原因。
     *
     * 为 null 时不显示按钮：没有删除能力时摆一个点不动的按钮，
     * 用户只会以为是自己没找到正确的入口（本仓既有口径）。
     */
    onDelete: (suspend () -> String?)? = null,
    /** 从回收站恢复；为 null 时不显示按钮。与 [onDelete] 用同一处提示位。 */
    onRestore: (suspend () -> String?)? = null,
    modifier: Modifier = Modifier,
) {
    val scope = rememberCoroutineScope()
    var editing by remember(note.id) { mutableStateOf(false) }
    var draftTitle by remember(note.id) { mutableStateOf(note.title) }
    var draftBody by remember(note.id) { mutableStateOf(note.bodyMd) }
    // 进入编辑那一刻的修订号。保存时带着它——期间若别处已经改过（当前修订前进），
    // 这次提交会被拒绝，而不是把对方的改动冲掉。
    var baseRevision by remember(note.id) { mutableStateOf(note.currentRevision) }
    var notice by remember(note.id) { mutableStateOf<String?>(null) }
    var noticeIsError by remember(note.id) { mutableStateOf(false) }
    var saving by remember(note.id) { mutableStateOf(false) }

    fun startEditing() {
        draftTitle = note.title
        draftBody = note.bodyMd
        baseRevision = note.currentRevision
        notice = null
        noticeIsError = false
        editing = true
    }

    /** 取消只丢草稿，不动笔记——用户点「取消」就是不想让这次改动发生。 */
    fun cancelEditing() {
        draftTitle = note.title
        draftBody = note.bodyMd
        editing = false
    }

    fun save() {
        val saveAction = onSave ?: return
        if (saving) return
        saving = true
        scope.launch {
            val outcome = saveAction(baseRevision, draftTitle, draftBody)
            saving = false
            when (outcome) {
                is NoteSaveOutcome.Saved -> {
                    editing = false
                    noticeIsError = false
                    notice = "已保存（修订 " + outcome.note.currentRevision + "）"
                }
                NoteSaveOutcome.Unchanged -> {
                    // 内容一个字都没改：不写盘、不推进修订，但也不算失败。
                    editing = false
                    noticeIsError = false
                    notice = "内容没有变化，未新增修订。"
                }
                is NoteSaveOutcome.Conflict -> {
                    // 保留草稿：用户还得把自己的字抄出来，直接清掉等于让他重写。
                    noticeIsError = true
                    notice = NoteEditing.conflictMessage(outcome.currentRevision)
                }
                is NoteSaveOutcome.Failed -> {
                    noticeIsError = true
                    notice = "保存失败：" + outcome.message
                }
                is NoteSaveOutcome.Missing -> {
                    noticeIsError = true
                    notice = "这篇笔记在本地已不存在，改动没有保存。"
                }
            }
        }
    }

    /**
     * 删除或恢复这篇笔记。
     *
     * 成功与否都要说：成功后用户以为还在回收站、失败后用户以为已删掉，
     * 两种误判都会让他做错下一步（比如对着已删除的笔记继续写）。
     *
     * [busy] 只防重复点击，不参与数据正确性——真正的原子性在存储层。
     */
    fun changeTrashState(action: (suspend () -> String?)?, failLabel: String) {
        if (action == null || saving) return
        saving = true
        scope.launch {
            val error = action()
            saving = false
            noticeIsError = error != null
            notice = error ?: failLabel
        }
    }

    // 返回键：编辑中先退回只读，不直接关掉详情——一步退两级会连草稿一起丢。
    PlatformBackHandler(enabled = true) {
        if (editing && !saving) cancelEditing() else onClose()
    }
    val jumps = NoteReferenceTargets.resolveAll(note.bodyMd, allNotes)
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (editing) {
                Text(
                    "编辑笔记",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.weight(1f),
                )
                TextButton(onClick = { cancelEditing() }, enabled = !saving) {
                    Text("取消")
                }
                TextButton(onClick = { save() }, enabled = !saving) {
                    Text(if (saving) "保存中…" else "保存")
                }
            } else {
                Text(
                    note.title,
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (onSave != null) {
                    OutlinedButton(
                        onClick = { startEditing() },
                        enabled = !saving,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    ) { Text("编辑") }
                }
                // 删除与恢复互斥，跟着当前笔记的删除态走。
                if (note.isDeleted && onRestore != null) {
                    OutlinedButton(
                        onClick = { changeTrashState(onRestore, "已从回收站恢复") },
                        enabled = !saving,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    ) { Text("从回收站恢复") }
                } else if (!note.isDeleted && onDelete != null) {
                    OutlinedButton(
                        onClick = { changeTrashState(onDelete, "已移入回收站") },
                        enabled = !saving,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    ) { Text("删除到回收站") }
                }
                IconButton(onClick = onClose) {
                    Icon(Icons.Filled.Close, contentDescription = "关闭笔记详情")
                }
            }
        }
        Text(
            if (editing) {
                "编辑中 · 基于修订 " + baseRevision
            } else {
                "修订 " + note.currentRevision + (if (onSave != null) " · 本机可编辑" else " · 只读")
            },
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (note.tags.isNotEmpty()) {
            Text(
                note.tags.joinToString(" · "),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(top = 4.dp),
            )
        }
        notice?.let { message ->
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = if (noticeIsError) {
                    MaterialTheme.colorScheme.error
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
                modifier = Modifier.padding(top = 8.dp),
            )
        }
        if (editing) {
            OutlinedTextField(
                value = draftTitle,
                onValueChange = { draftTitle = it },
                label = { Text("标题") },
                singleLine = true,
                enabled = !saving,
                modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
            )
            OutlinedTextField(
                value = draftBody,
                onValueChange = { draftBody = it },
                label = { Text("正文（Markdown）") },
                enabled = !saving,
                // 正文可能很长：给一个下限而不是固定高度，长文能在滚动容器里继续长。
                modifier = Modifier.fillMaxWidth().heightIn(min = 240.dp).padding(top = 8.dp),
            )
            Text(
                "保存会新增一版修订；标题与正文都没改时不会推进修订号。",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 6.dp),
            )
        } else {
            // 正文用共享渲染器：与桌面一致的行内样式，不再自己写一套。
            MarkdownText(
                markdown = note.bodyMd,
                modifier = Modifier.padding(top = 12.dp),
            )
        }
        if (jumps.isNotEmpty()) {
            Text(
                "引用与嵌入（" + jumps.size.toString() + "）",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(top = 24.dp, bottom = 4.dp),
            )
            jumps.forEach { jump ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 3.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(MaterialTheme.colorScheme.surfaceVariant)
                        .clickable(enabled = jump.canJump) { jump.target?.let(onOpenNote) }
                        .padding(10.dp),
                ) {
                    // 显示真实引用内容：桌面的引用块第一行就是「《标题》：摘录」。
                    // 早先这里显示 `noteId#blockId`，那是自造语法的残留，对真实数据是空的。
                    Text(
                        (if (jump.reference.embed) "[嵌入] " else "[引用] ") +
                            "《" + jump.reference.title + "》：" + jump.reference.excerpt,
                        style = MaterialTheme.typography.bodyMedium,
                        color = if (jump.canJump) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            // 跳不了的要明显不同：否则用户会以为「点了没反应是我手滑」。
                            MaterialTheme.colorScheme.error
                        },
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
                    jump.reason?.let { reason ->
                        Text(
                            reason,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.padding(top = 2.dp),
                        )
                    }
                }
            }
        }
    }
}
