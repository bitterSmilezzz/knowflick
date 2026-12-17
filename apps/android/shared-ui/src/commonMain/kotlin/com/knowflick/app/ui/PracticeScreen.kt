package com.knowflick.app.ui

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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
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
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.knowflick.app.domain.GradeResult
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionType
import com.knowflick.app.ui.common.PlatformBackHandler

/**
 * 题库练习（D-01 第二阶段：只读/练习）。
 *
 * 题型与判分口径与桌面一致：选择/多选填选项键，判断题选对错，主观题对照参考答案自评
 * （>= 0.6 记为掌握）。错题本按每道题最近一次作答判定，答对后自动移出。
 */
@Composable
fun PracticeScreen(
    questions: List<PracticeQuestion>,
    wrongIds: Set<String>,
    answeredCount: Int,
    onAnswer: (PracticeQuestion, raw: String, selfScore: Double?) -> GradeResult?,
    onCreateJudge: (stem: String, correct: Boolean) -> Boolean,
    onExit: () -> Unit,
    statusMessage: String? = null,
) {
    PlatformBackHandler { onExit() }

    var onlyWrong by rememberSaveable { mutableStateOf(false) }
    var currentId by rememberSaveable { mutableStateOf<String?>(null) }
    var showCreate by remember { mutableStateOf(false) }
    var localNotice by remember { mutableStateOf<String?>(null) }

    val filtered = if (onlyWrong) {
        questions.filter { it.id in wrongIds }
    } else {
        questions
    }
    val current = filtered.firstOrNull { it.id == currentId } ?: filtered.firstOrNull()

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
                Icon(
                    Icons.Filled.Close,
                    contentDescription = "退出题库练习",
                    tint = MaterialTheme.colorScheme.onBackground,
                )
            }
            Text(
                "题库练习",
                color = MaterialTheme.colorScheme.onBackground,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Serif,
            )
            Spacer(Modifier.width(8.dp))
            CountBadge("题目 ${questions.size}")
            if (wrongIds.isNotEmpty()) {
                Spacer(Modifier.width(6.dp))
                CountBadge("错题 ${wrongIds.size}", warn = true)
            }
            Spacer(Modifier.weight(1f))
            TextButton(onClick = { showCreate = true }) {
                Text("新建", fontSize = 12.sp)
            }
        }

        val message = localNotice ?: statusMessage
        if (!message.isNullOrBlank()) {
            Text(
                message,
                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.65f),
                fontSize = 11.sp,
                modifier = Modifier.padding(horizontal = 18.dp, vertical = 2.dp),
            )
        }

        if (questions.isEmpty()) {
            Column(
                Modifier
                    .fillMaxSize()
                    .padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text(
                    "题库里还没有题目",
                    color = MaterialTheme.colorScheme.onBackground,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.height(6.dp))
                Text(
                    "先新建一道判断题，作答后会自动记入练习记录与错题本。",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(14.dp))
                Button(
                    onClick = { showCreate = true },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.onBackground,
                        contentColor = MaterialTheme.colorScheme.background,
                    ),
                ) {
                    Text("新建判断题", fontSize = 13.sp)
                }
            }
        } else {
            Column(
                Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 4.dp),
            ) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterBadge(
                        label = "全部 ${questions.size}",
                        selected = !onlyWrong,
                        onClick = { onlyWrong = false; currentId = null; localNotice = null },
                    )
                    FilterBadge(
                        label = "错题本 ${wrongIds.size}",
                        selected = onlyWrong,
                        onClick = { onlyWrong = true; currentId = null; localNotice = null },
                    )
                    Spacer(Modifier.weight(1f))
                    Text(
                        "已作答 $answeredCount 次",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.5f),
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        modifier = Modifier.align(Alignment.CenterVertically),
                    )
                }
                Spacer(Modifier.height(12.dp))

                if (current == null) {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .padding(vertical = 40.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(
                            "错题本是空的",
                            color = MaterialTheme.colorScheme.onBackground,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            "答错的题会出现在这里，最近一次答对后自动移出。",
                            color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                            fontSize = 12.sp,
                        )
                        Spacer(Modifier.height(12.dp))
                        OutlinedButton(onClick = { onlyWrong = false }) {
                            Text("查看全部题目", fontSize = 13.sp)
                        }
                    }
                } else {
                    QuestionCard(
                        question = current,
                        index = filtered.indexOfFirst { it.id == current.id } + 1,
                        total = filtered.size,
                        isWrong = current.id in wrongIds,
                        onAnswer = { raw, selfScore ->
                            localNotice = null
                            val result = onAnswer(current, raw, selfScore)
                            if (result == null) {
                                localNotice = "作答保存失败，请重试（检查存储空间）"
                            }
                            result
                        },
                    )
                    Spacer(Modifier.height(12.dp))
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        val pos = filtered.indexOfFirst { it.id == current.id }
                        OutlinedButton(
                            enabled = filtered.size > 1,
                            onClick = {
                                val prev = if (pos > 0) pos - 1 else filtered.lastIndex
                                currentId = filtered[prev].id
                                localNotice = null
                            },
                        ) {
                            Text("上一题", fontSize = 13.sp)
                        }
                        OutlinedButton(
                            enabled = filtered.size > 1,
                            onClick = {
                                val next = if (pos < filtered.lastIndex) pos + 1 else 0
                                currentId = filtered[next].id
                                localNotice = null
                            },
                        ) {
                            Text("下一题", fontSize = 13.sp)
                        }
                    }
                    Spacer(Modifier.height(24.dp))
                }
            }
        }
    }

    if (showCreate) {
        CreateJudgeDialog(
            onDismiss = { showCreate = false },
            onCreate = { stem, correct ->
                val ok = onCreateJudge(stem, correct)
                if (ok) {
                    showCreate = false
                    onlyWrong = false
                    localNotice = "已新建判断题"
                }
                ok
            },
        )
    }
}

@Composable
private fun QuestionCard(
    question: PracticeQuestion,
    index: Int,
    total: Int,
    isWrong: Boolean,
    onAnswer: (raw: String, selfScore: Double?) -> GradeResult?,
) {
    var selectionKeys by remember(question.id) { mutableStateOf<List<String>>(emptyList()) }
    var judgeChoice by remember(question.id) { mutableStateOf<Boolean?>(null) }
    var caseText by remember(question.id) { mutableStateOf("") }
    var selfScore by remember(question.id) { mutableStateOf<Double?>(null) }
    var feedback by remember(question.id) { mutableStateOf<GradeResult?>(null) }

    val raw = when (question.type) {
        QuestionType.SINGLE, QuestionType.MULTI -> selectionKeys.sorted().joinToString(",")
        QuestionType.JUDGE -> when (judgeChoice) {
            true -> "对"
            false -> "错"
            null -> ""
        }
        QuestionType.CASE -> caseText.trim()
    }
    val canSubmit = when (question.type) {
        QuestionType.SINGLE, QuestionType.MULTI -> selectionKeys.isNotEmpty()
        QuestionType.JUDGE -> judgeChoice != null
        QuestionType.CASE -> caseText.trim().isNotEmpty() && selfScore != null
    }

    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f))
            .border(
                1.dp,
                if (isWrong) EditorialColor.aiAmber.copy(alpha = 0.35f)
                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.10f),
                RoundedCornerShape(14.dp),
            )
            .padding(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                "${questionTypeLabel(question.type)} · $index / $total",
                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
            )
            if (isWrong) {
                Spacer(Modifier.width(8.dp))
                Text(
                    "错题",
                    color = EditorialColor.aiAmber,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
        Spacer(Modifier.height(8.dp))
        Text(
            question.stem,
            color = MaterialTheme.colorScheme.onBackground,
            fontSize = 16.sp,
            fontWeight = FontWeight.SemiBold,
            lineHeight = 23.sp,
        )
        Spacer(Modifier.height(12.dp))

        when (question.type) {
            QuestionType.SINGLE, QuestionType.MULTI -> {
                question.options.forEachIndexed { idx, option ->
                    val key = optionKey(idx)
                    val selected = key in selectionKeys
                    OptionRow(
                        label = optionLabel(idx, option),
                        selected = selected,
                        onClick = {
                            if (feedback == null) {
                                selectionKeys = when (question.type) {
                                    QuestionType.SINGLE -> listOf(key)
                                    else -> if (selected) selectionKeys - key else selectionKeys + key
                                }
                            }
                        },
                    )
                    Spacer(Modifier.height(8.dp))
                }
            }
            QuestionType.JUDGE -> {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    ChoiceButton(
                        label = "对",
                        selected = judgeChoice == true,
                        enabled = feedback == null,
                        onClick = { judgeChoice = true },
                    )
                    ChoiceButton(
                        label = "错",
                        selected = judgeChoice == false,
                        enabled = feedback == null,
                        onClick = { judgeChoice = false },
                    )
                }
            }
            QuestionType.CASE -> {
                if (question.answer.reference.isNotEmpty()) {
                    Text(
                        "请先作答，再对照参考答案自评掌握程度。",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                        fontSize = 12.sp,
                    )
                    Spacer(Modifier.height(8.dp))
                }
                OutlinedTextField(
                    value = caseText,
                    onValueChange = { if (feedback == null) caseText = it },
                    enabled = feedback == null,
                    modifier = Modifier.fillMaxWidth(),
                    placeholder = { Text("写下你的回答…", fontSize = 13.sp) },
                    minLines = 3,
                )
                Spacer(Modifier.height(10.dp))
                SelfScoreRow(
                    selected = selfScore,
                    enabled = feedback == null,
                    onSelect = { selfScore = it },
                )
            }
        }

        Spacer(Modifier.height(14.dp))
        if (feedback == null) {
            Button(
                enabled = canSubmit,
                onClick = {
                    val result = onAnswer(raw, if (question.type == QuestionType.CASE) selfScore else null)
                    if (result != null) feedback = result
                },
                modifier = Modifier.fillMaxWidth(),
                colors = ButtonDefaults.buttonColors(
                    containerColor = MaterialTheme.colorScheme.onBackground,
                    contentColor = MaterialTheme.colorScheme.background,
                ),
            ) {
                Text("提交答案", fontSize = 13.sp)
            }
        } else {
            val result = feedback!!
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(
                        if (result.correct) EditorialColor.likeGreen.copy(alpha = 0.12f)
                        else MaterialTheme.colorScheme.error.copy(alpha = 0.10f),
                    )
                    .padding(12.dp),
            ) {
                Text(
                    if (result.correct) "回答正确" else "回答错误",
                    color = if (result.correct) EditorialColor.likeGreen else MaterialTheme.colorScheme.error,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    "正确答案：${answerLabel(question)}",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.75f),
                    fontSize = 12.sp,
                )
                if (question.type == QuestionType.CASE && question.answer.reference.isNotEmpty()) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        "参考答案：${question.answer.reference}",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.75f),
                        fontSize = 12.sp,
                    )
                }
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = {
                            selectionKeys = emptyList()
                            judgeChoice = null
                            caseText = ""
                            selfScore = null
                            feedback = null
                        },
                    ) {
                        Text("再做一次", fontSize = 12.sp)
                    }
                }
            }
        }
    }
}

@Composable
private fun OptionRow(label: String, selected: Boolean, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(
                if (selected) EditorialColor.aiAmber.copy(alpha = 0.14f)
                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f),
            )
            .border(
                1.dp,
                if (selected) EditorialColor.aiAmber.copy(alpha = 0.55f)
                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.12f),
                RoundedCornerShape(10.dp),
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            label,
            color = if (selected) MaterialTheme.colorScheme.onBackground else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.82f),
            fontSize = 13.sp,
            lineHeight = 19.sp,
        )
    }
}

@Composable
private fun ChoiceButton(label: String, selected: Boolean, enabled: Boolean, onClick: () -> Unit) {
    OutlinedButton(
        enabled = enabled,
        onClick = onClick,
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = if (selected) EditorialColor.aiAmber.copy(alpha = 0.16f) else Color.Transparent,
            contentColor = if (selected) EditorialColor.aiAmber else MaterialTheme.colorScheme.onBackground,
        ),
        border = androidx.compose.foundation.BorderStroke(
            1.dp,
            if (selected) EditorialColor.aiAmber.copy(alpha = 0.55f)
            else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.18f),
        ),
    ) {
        Text(label, fontSize = 13.sp, fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal)
    }
}

@Composable
private fun SelfScoreRow(selected: Double?, enabled: Boolean, onSelect: (Double) -> Unit) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Text(
            "自评掌握度",
            color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
            fontSize = 12.sp,
        )
        for (score in listOf(0.0, 0.3, 0.6, 0.8, 1.0)) {
            val active = selected == score
            Box(
                Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .background(
                        if (active) EditorialColor.aiAmber.copy(alpha = 0.18f)
                        else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.05f),
                    )
                    .border(
                        1.dp,
                        if (active) EditorialColor.aiAmber.copy(alpha = 0.5f)
                        else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.12f),
                        RoundedCornerShape(8.dp),
                    )
                    .clickable(enabled = enabled) { onSelect(score) }
                    .padding(horizontal = 8.dp, vertical = 5.dp),
            ) {
                Text(
                    score.toString(),
                    color = if (active) EditorialColor.aiAmber else MaterialTheme.colorScheme.onBackground.copy(alpha = if (enabled) 0.8f else 0.4f),
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = if (active) FontWeight.Bold else FontWeight.Normal,
                )
            }
        }
    }
}

@Composable
private fun CountBadge(text: String, warn: Boolean = false) {
    val color = if (warn) EditorialColor.aiAmber else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f)
    Box(
        Modifier
            .clip(RoundedCornerShape(6.dp))
            .background(color.copy(alpha = if (warn) 0.16f else 0.06f))
            .border(1.dp, color.copy(alpha = if (warn) 0.35f else 0.12f), RoundedCornerShape(6.dp))
            .padding(horizontal = 6.dp, vertical = 2.dp),
    ) {
        Text(
            text,
            color = color,
            fontSize = 10.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
    }
}

@Composable
private fun FilterBadge(label: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(9.dp))
            .background(
                if (selected) MaterialTheme.colorScheme.onBackground
                else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.05f),
            )
            .border(
                1.dp,
                MaterialTheme.colorScheme.onBackground.copy(alpha = if (selected) 0f else 0.14f),
                RoundedCornerShape(9.dp),
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 6.dp),
    ) {
        Text(
            label,
            color = if (selected) MaterialTheme.colorScheme.background else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.75f),
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
        )
    }
}

@Composable
private fun CreateJudgeDialog(
    onDismiss: () -> Unit,
    onCreate: (stem: String, correct: Boolean) -> Boolean,
) {
    var stem by remember { mutableStateOf("") }
    var correct by remember { mutableStateOf<Boolean?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("新建判断题", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column {
                OutlinedTextField(
                    value = stem,
                    onValueChange = { stem = it; error = null },
                    modifier = Modifier.fillMaxWidth(),
                    placeholder = { Text("输入题干…", fontSize = 13.sp) },
                    minLines = 2,
                )
                Spacer(Modifier.height(12.dp))
                Text(
                    "正确答案",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(6.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    ChoiceButton(label = "对", selected = correct == true, enabled = true, onClick = { correct = true; error = null })
                    ChoiceButton(label = "错", selected = correct == false, enabled = true, onClick = { correct = false; error = null })
                }
                if (error != null) {
                    Spacer(Modifier.height(8.dp))
                    Text(error!!, color = MaterialTheme.colorScheme.error, fontSize = 11.sp)
                }
            }
        },
        confirmButton = {
            TextButton(onClick = {
                val answer = correct
                if (stem.trim().isEmpty()) {
                    error = "题干不能为空"
                } else if (answer == null) {
                    error = "请选择正确答案"
                } else if (!onCreate(stem, answer)) {
                    error = "创建失败，请检查存储空间后重试"
                }
            }) {
                Text("创建", fontSize = 13.sp)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消", fontSize = 13.sp)
            }
        },
    )
}

private fun questionTypeLabel(type: QuestionType): String = when (type) {
    QuestionType.SINGLE -> "单选题"
    QuestionType.MULTI -> "多选题"
    QuestionType.JUDGE -> "判断题"
    QuestionType.CASE -> "主观题"
}

private fun optionKey(index: Int): String = ('A' + index).toString()

private fun optionLabel(index: Int, raw: String): String {
    val key = optionKey(index)
    val trimmed = raw.trim()
    if (trimmed.startsWith("$key.") || trimmed.startsWith("$key、") || trimmed.startsWith("$key)") || trimmed.startsWith("$key）")) {
        return trimmed
    }
    return "$key. $trimmed"
}

private fun answerLabel(question: PracticeQuestion): String = when (question.type) {
    QuestionType.SINGLE, QuestionType.MULTI -> question.answer.keys.joinToString(", ").ifEmpty { "未设置" }
    QuestionType.JUDGE -> when (question.answer.bool) {
        true -> "对"
        false -> "错"
        null -> "未设置"
    }
    QuestionType.CASE -> question.answer.reference.ifEmpty { "主观题按自评判定（≥ 0.6 为掌握）" }
}
