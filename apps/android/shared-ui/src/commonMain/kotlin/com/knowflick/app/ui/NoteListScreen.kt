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
 * 只读：P3-5.2 可编辑需要修订号的写入协议，尚未落地。所以这一屏没有编辑入口——
 * 给半个编辑会让用户遇到「有时能改有时不能」。
 *
 * 数据由宿主注入（与其它页面同一模式）：这一屏不读库、不读文件，只负责显示。
 */
@Composable
fun NoteListScreen(
    notes: List<NoteView>,
    onOpen: (NoteView) -> Unit,
    onPickFile: () -> Unit,
    onClose: () -> Unit,
    /** 导入时被跳过的条数：读不出来时必须说清「丢了什么」，不能静默。 */
    skippedOnImport: Int = 0,
) {
    // 返回键在本屏内部处理，不外移到宿主（本仓踩过「返回语义拆在两个文件里」的坑）。
    PlatformBackHandler(enabled = true) { onClose() }
    val visible = NoteList.visible(notes)
    Column(modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).padding(16.dp)) {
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
            "这里是桌面端导出的笔记原文，只读。可编辑需要修订协议，目前还没有。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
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
        if (visible.isEmpty()) {
            Text(
                "还没有笔记。选择桌面端导出的 notes.json 就能在这里看到原文。",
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
                        .background(MaterialTheme.colorScheme.surfaceVariant)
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