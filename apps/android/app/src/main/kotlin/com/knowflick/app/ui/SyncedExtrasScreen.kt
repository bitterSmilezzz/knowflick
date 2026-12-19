package com.knowflick.app.ui

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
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
import androidx.compose.runtime.saveable.rememberSaveable
import kotlinx.coroutines.launch
import androidx.compose.foundation.clickable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.knowflick.app.data.SyncExtrasStore
import com.knowflick.app.domain.GradeResult
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionGrader
import com.knowflick.app.domain.QuestionType
import com.knowflick.app.ui.common.PlatformBackHandler

/**
 * 同步内容（只读）：展示从桌面同步 v2 缓存的扩展实体（题目/信息流收藏/学习目标/产物/碎片/转写）。
 * 当前仅只读展示，完整的学习/信息流交互页面在后续阶段补齐。
 */
@Composable
fun SyncedExtrasScreen(
    items: List<SyncExtrasStore.Item>,
    error: String?,
    onRefresh: () -> Unit,
    onExit: () -> Unit,
    onSaveAsNote: suspend (SyncExtrasStore.Item) -> String? = { null },
) {
    PlatformBackHandler { onExit() }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var expandedKey by remember { mutableStateOf<String?>(null) }
    var filterKind by rememberSaveable { mutableStateOf<String?>(null) }
    var notice by remember { mutableStateOf<String?>(null) }
    var savingKey by remember { mutableStateOf<String?>(null) }
    val kindsPresent = remember(items) {
        items.map { it.kind }.distinct().sortedBy { kindOrder(it) }
    }
    val filtered = remember(items, filterKind) {
        if (filterKind == null) items else items.filter { it.kind == filterKind }
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onExit) {
                Icon(Icons.Filled.Close, contentDescription = "退出同步内容", tint = MaterialTheme.colorScheme.onBackground)
            }
            Text(
                "同步内容",
                color = MaterialTheme.colorScheme.onBackground,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Serif,
            )
            Spacer(Modifier.width(8.dp))
            Text(
                "只读缓存 · 来自桌面同步",
                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
            )
            Spacer(Modifier.weight(1f))
            TextButton(onClick = onRefresh) { Text("刷新", fontSize = 12.sp) }
        }
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 4.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            error?.let {
                Text(it, color = MaterialTheme.colorScheme.error, fontSize = 12.sp)
            }
            notice?.let {
                Text(it, color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.7f), fontSize = 12.sp)
            }
            if (items.isEmpty()) {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .padding(vertical = 48.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        "还没有同步内容",
                        color = MaterialTheme.colorScheme.onBackground,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "在「查看笔记原文」的同步面板配置并运行一次同步后，题目、信息流收藏、学习目标等会出现在这里。",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                        fontSize = 12.sp,
                    )
                }
            } else {
                Row(
                    Modifier.fillMaxWidth().padding(bottom = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    FilterChipBadge("全部 ${items.size}", selected = filterKind == null) {
                        filterKind = null
                        expandedKey = null
                    }
                    for (kind in kindsPresent) {
                        val count = items.count { it.kind == kind }
                        FilterChipBadge("${SyncExtrasStore.kindLabel(kind)} $count", selected = filterKind == kind) {
                            filterKind = if (filterKind == kind) null else kind
                            expandedKey = null
                        }
                    }
                }
                Text(
                    "共 ${filtered.size} 条 · 按最新修订显示",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                    fontSize = 11.sp,
                )
                if (filtered.isEmpty()) {
                    Text(
                        "该类型暂无内容",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                        fontSize = 12.sp,
                        modifier = Modifier.padding(vertical = 24.dp),
                    )
                }
                for (item in filtered.sortedWith(compareByDescending<SyncExtrasStore.Item> { it.updatedAt }.thenBy { it.kind }.thenBy { it.id })) {
                    val rowKey = item.kind + "/" + item.id
                    val expanded = expandedKey == rowKey
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(MaterialTheme.colorScheme.onBackground.copy(alpha = if (expanded) 0.07f else 0.04f))
                            .border(
                                1.dp,
                                if (expanded) EditorialColor.aiAmber.copy(alpha = 0.35f)
                                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.10f),
                                RoundedCornerShape(12.dp),
                            )
                            .clickable { expandedKey = if (expanded) null else rowKey }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(EditorialColor.aiAmber.copy(alpha = 0.14f))
                                    .padding(horizontal = 6.dp, vertical = 2.dp),
                            ) {
                                Text(
                                    SyncExtrasStore.kindLabel(item.kind),
                                    color = EditorialColor.aiAmber,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                )
                            }
                            Spacer(Modifier.width(8.dp))
                            Text(
                                "r${item.revision}",
                                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.45f),
                                fontSize = 10.sp,
                                fontFamily = FontFamily.Monospace,
                            )
                        }
                        Spacer(Modifier.height(6.dp))
                        Text(
                            item.title,
                            color = MaterialTheme.colorScheme.onBackground,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        if (item.summary.isNotBlank()) {
                            Spacer(Modifier.height(3.dp))
                            Text(
                                item.summary,
                                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.68f),
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                            )
                        }
                        if (expanded) {
                            val detail = SyncExtrasStore.detailText(item.kind, item.rawJson)
                            if (detail.isNotBlank()) {
                                Spacer(Modifier.height(8.dp))
                                Text(
                                    detail,
                                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.82f),
                                    fontSize = 12.sp,
                                    lineHeight = 18.sp,
                                )
                            }
                            SyncExtrasStore.toOpenUrl(item)?.let { url ->
                                Spacer(Modifier.height(8.dp))
                                OutlinedButton(
                                    onClick = {
                                        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
                                    },
                                ) {
                                    Text("打开链接", fontSize = 12.sp)
                                }
                            }
                            if (SyncExtrasStore.toNoteDraft(item) != null) {
                                Spacer(Modifier.height(8.dp))
                                OutlinedButton(
                                    enabled = savingKey == null,
                                    onClick = {
                                        savingKey = rowKey
                                        notice = null
                                        scope.launch {
                                            val failure = onSaveAsNote(item)
                                            savingKey = null
                                            notice = failure ?: "已保存为本地笔记，下次同步会推送到桌面。"
                                        }
                                    },
                                ) {
                                    Text(if (savingKey == rowKey) "保存中…" else "保存为本地笔记", fontSize = 12.sp)
                                }
                            }
                            if (item.kind == SyncExtrasStore.KIND_QUESTION) {
                                SyncExtrasStore.toPracticeQuestion(item)?.let { question ->
                                    Spacer(Modifier.height(8.dp))
                                    QuestionPracticeBlock(question = question, stateKey = rowKey)
                                }
                            }
                        } else {
                            Spacer(Modifier.height(4.dp))
                            Text(
                                "点按展开详情",
                                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.35f),
                                fontSize = 10.sp,
                            )
                        }
                    }
                }
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}


private fun kindOrder(kind: String): Int = when (kind) {
    SyncExtrasStore.KIND_QUESTION -> 0
    SyncExtrasStore.KIND_FEED_SAVED -> 1
    SyncExtrasStore.KIND_LEARNING_GOAL -> 2
    SyncExtrasStore.KIND_ARTIFACT -> 3
    SyncExtrasStore.KIND_NOTE_FRAGMENT -> 4
    SyncExtrasStore.KIND_TRANSCRIPT -> 5
    else -> 9
}

@Composable
private fun FilterChipBadge(label: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(9.dp))
            .background(
                if (selected) MaterialTheme.colorScheme.onBackground
                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.05f),
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 5.dp),
    ) {
        Text(
            label,
            color = if (selected) MaterialTheme.colorScheme.background else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.75f),
            fontSize = 11.sp,
            fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
        )
    }
}


@Composable
private fun QuestionPracticeBlock(question: PracticeQuestion, stateKey: String) {
    var input by remember(stateKey) { mutableStateOf("") }
    var result by remember(stateKey) { mutableStateOf<GradeResult?>(null) }
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f))
            .padding(10.dp),
    ) {
        Text(
            "本地练习（不落库）",
            color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
            fontSize = 10.sp,
        )
        Spacer(Modifier.height(6.dp))
        OutlinedTextField(
            value = input,
            onValueChange = { input = it; result = null },
            modifier = Modifier.fillMaxWidth(),
            placeholder = {
                Text(
                    if (question.type == QuestionType.CASE) "输入你的答案后对照参考" else "输入答案（如 A、AB、对/错）",
                    fontSize = 12.sp,
                )
            },
            singleLine = true,
        )
        Spacer(Modifier.height(6.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Button(
                enabled = input.isNotBlank(),
                onClick = { result = QuestionGrader.grade(question, input) },
            ) {
                Text("检查答案", fontSize = 12.sp)
            }
            result?.let { graded ->
                Spacer(Modifier.width(10.dp))
                val correct = if (question.type == QuestionType.CASE) {
                    question.answer.reference.isNotBlank()
                } else {
                    graded.correct
                }
                val label = when {
                    question.type == QuestionType.CASE -> "已对照参考答案"
                    graded.correct -> "回答正确"
                    else -> "回答错误"
                }
                Text(
                    label,
                    color = if (correct) EditorialColor.likeGreen else MaterialTheme.colorScheme.error,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
    }
}
