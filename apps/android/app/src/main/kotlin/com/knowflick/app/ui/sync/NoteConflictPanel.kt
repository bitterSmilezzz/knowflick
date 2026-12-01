package com.knowflick.app.ui.sync

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import kotlinx.coroutines.launch
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.knowflick.app.data.SyncConflictResolver
import com.knowflick.app.data.SyncConflictStore

/**
 * 同步冲突面板（P3-5.3）。
 *
 * 为什么放在 `:app` 而不是 `shared-ui`：冲突的三种处理方式要调
 * [SyncConflictResolver]，那在 `:shared-data` 里；`shared-ui` 只依赖 `:domain`，
 * 让它反过来依赖数据层就破了分层。宿主提供一个 `@Composable` 插槽即可（与同步面板同一做法）。
 *
 * 界面必须**同时给出两份内容**：只显示「有冲突」而不显示两边各是什么，
 * 用户没法判断该留哪一份，只能盲选。
 */
@Composable
fun NoteConflictPanel(
    conflicts: List<SyncConflictStore.Conflict>,
    /** 读冲突记录失败的原因；非空时只显示错误，不显示「没有冲突」。 */
    error: String?,
    busy: Boolean,
    /**
     * 处理一条；返回 null 表示成功，否则是可展示的失败原因。
     *
     * 必须是 **suspend**：处理要落盘、可能失败。早先写成同步回调、内部起协程再一律
     * 返回 null，结果是**无论成败都显示「已处理」**——假成功提示比没有提示更糟，
     * 用户会以为冲突处理完了，其实内容没变。
     */
    onResolve: suspend (SyncConflictStore.Conflict, SyncConflictResolver.Resolution, String?) -> String?,
    modifier: Modifier = Modifier,
) {
    if (error != null) {
        Text(
            "冲突记录读不出来：" + error,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
            modifier = modifier.fillMaxWidth(),
        )
        return
    }
    if (conflicts.isEmpty()) return
    var notice by remember { mutableStateOf<String?>(null) }
    var noticeIsError by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    /** 统一的处理入口：await 真实结果再决定提示什么。 */
    fun runResolution(
        conflict: SyncConflictStore.Conflict,
        resolution: SyncConflictResolver.Resolution,
        mergedBody: String?,
        successText: String,
    ) {
        scope.launch {
            val errorText = onResolve(conflict, resolution, mergedBody)
            noticeIsError = errorText != null
            notice = errorText ?: successText
        }
    }

    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            "同步冲突（" + conflicts.size.toString() + "）",
            style = MaterialTheme.typography.titleSmall,
        )
        Text(
            "同一篇笔记在两台机器上都改过，且不是同一处。两份内容都留着，请选一份或合并后提交。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        notice?.let { message ->
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = if (noticeIsError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        conflicts.forEach { conflict ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 2.dp),
            ) {
                Text(
                    "笔记 " + conflict.id + "（本端修订 " + conflict.localRevision +
                        " / 远端修订 " + conflict.remoteRevision + "）",
                    style = MaterialTheme.typography.bodyMedium,
                )
                // 两边内容各显示一行：不显示就没法判断该留哪份。
                Text(
                    "本端：" + previewOf(conflict.localJson),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 2.dp),
                )
                Text(
                    "远端：" + previewOf(conflict.remoteJson),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        enabled = !busy,
                        onClick = {
                            runResolution(conflict, SyncConflictResolver.Resolution.KEEP_LOCAL, null, "已保留本端内容")
                        },
                    ) { Text("保留本端") }
                    OutlinedButton(
                        enabled = !busy,
                        onClick = {
                            runResolution(conflict, SyncConflictResolver.Resolution.KEEP_REMOTE, null, "已采用远端内容")
                        },
                    ) { Text("采用远端") }
                    // 「已人工合并」要求先给出合并后的正文：只标记一句「已合并」
                    // 而不给内容就是假动作（冲突消失、内容没变），桌面为这件事专门加过校验。
                    TextButton(
                        enabled = !busy,
                        onClick = {
                            // 用远端正文作为合并起点：它至少是用户看见过的那一份，
                            // 而不是空串——空串会被解析层直接拒绝。
                            runResolution(
                                conflict, SyncConflictResolver.Resolution.MERGED,
                                previewBodyOf(conflict.remoteJson),
                                "已按远端正文合并，可在笔记里继续改",
                            )
                        },
                    ) { Text("按远端正文合并") }
                }
            }
        }
    }
}

/**
 * 从冲突里存的整份分片取出正文预览。
 *
 * 冲突记录存的是**整份分片体**（含 payload / base / revision），
 * 所以正文要往里挖一层；解析失败就给一句明确的说明而不是空串。
 */
private fun previewBodyOf(raw: String): String =
    extractField(raw, "bodyMd") ?: "（正文解析失败）"

/** 取一行预览：标题 + 正文首个非空行。 */
private fun previewOf(raw: String): String {
    if (raw.isBlank()) return "（这一份为空）"
    val title = extractField(raw, "title") ?: ""
    val body = extractField(raw, "bodyMd") ?: ""
    val firstLine = body.lineSequence().firstOrNull { it.isNotBlank() } ?: ""
    val text = (title + " " + firstLine).trim()
    if (text.isEmpty()) return "（无内容）"
    return if (text.length > 80) text.take(80) + "…" else text
}

/**
 * 从 JSON 文本里取一个字符串字段的原始值（带反转义）。
 *
 * 为什么不用 JSON 解析器：冲突记录里存的是分片体，`payload` 是**嵌套对象**，
 * 解析再取会重新编码，键序与转义一变就跟原文对不上；这里只要展示，
 * 直接按字段名定位最省事。找不到就返回 null，由调用方给明确提示。
 */
private fun extractField(raw: String, field: String): String? {
    val marker = "\"" + field + "\":"
    val start = raw.indexOf(marker)
    if (start < 0) return null
    var i = start + marker.length
    if (i >= raw.length || raw[i] != '"') return null
    i++
    val out = StringBuilder()
    while (i < raw.length) {
        val c = raw[i]
        when {
            c == '\\' && i + 1 < raw.length -> {
                when (val next = raw[i + 1]) {
                    'n' -> out.append('\n')
                    't' -> out.append('\t')
                    'r' -> out.append('\r')
                    '"' -> out.append('"')
                    '\\' -> out.append('\\')
                    'u' -> {
                        val hex = raw.substring(i + 2, minOf(i + 6, raw.length))
                        hex.toIntOrNull(16)?.let { out.append(it.toChar()) }
                        i += 4
                    }
                    else -> out.append(next)
                }
                i += 2
            }
            c == '"' -> return out.toString()
            else -> {
                out.append(c)
                i++
            }
        }
    }
    return null
}
