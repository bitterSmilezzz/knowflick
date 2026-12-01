package com.knowflick.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.knowflick.app.domain.NoteReferenceTargets
import com.knowflick.app.domain.NoteView
import com.knowflick.app.ui.common.MarkdownText
import com.knowflick.app.ui.common.PlatformBackHandler

/**
 * 笔记详情（P3-5.1 的「正文」与「块引用跳转」）。
 *
 * 只读：没有编辑入口。P3-5.2 可编辑需要修订写入协议，给半个编辑会让用户
 * 遇到「有时能改有时不能」。
 *
 * 块引用为什么要单独列出来：正文渲染出来是纯文本，`[[n2#b7]]` 在文本里点不到。
 * 所以在正文下面给一组可点的引用，点了跳到目标笔记。跳不了的要说明原因——
 * 静默不显示会让用户以为「我没写过引用」。
 */
@Composable
fun NoteDetailScreen(
    note: NoteView,
    allNotes: List<NoteView>,
    onOpenNote: (NoteView) -> Unit,
    onClose: () -> Unit,
) {
    PlatformBackHandler(enabled = true) { onClose() }
    val jumps = NoteReferenceTargets.resolveAll(note.bodyMd, allNotes)
    Column(
        modifier = Modifier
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
            Text(
                note.title,
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = onClose) {
                Icon(Icons.Filled.Close, contentDescription = "关闭笔记详情")
            }
        }
        Text(
            "只读 · 修订 " + note.currentRevision.toString(),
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
        // 正文用共享渲染器：与桌面一致的行内样式，不再自己写一套。
        MarkdownText(
            markdown = note.bodyMd,
            modifier = Modifier.padding(top = 12.dp),
        )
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