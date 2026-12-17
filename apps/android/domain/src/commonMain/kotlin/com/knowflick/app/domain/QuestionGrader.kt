package com.knowflick.app.domain

/** 题库题型与判分规则（与桌面 `internal/questions` 及题库练习页口径一致）。 */
enum class QuestionType(val wire: String) {
    SINGLE("single"),
    MULTI("multi"),
    JUDGE("judge"),
    CASE("case"),
}

data class PracticeAnswer(
    val keys: List<String> = emptyList(),
    val bool: Boolean? = null,
    val reference: String = "",
)

data class PracticeQuestion(
    val id: String,
    val type: QuestionType,
    val stem: String,
    val options: List<String> = emptyList(),
    val answer: PracticeAnswer,
)

data class GradeResult(
    val correct: Boolean,
    val responseJson: String,
    val normalized: String,
)

object QuestionGrader {

    fun parseOptionKeys(raw: String): List<String> {
        val seen = LinkedHashSet<String>()
        for (part in raw.split(',', '，', ' ', '\t', '\n')) {
            val key = part.trim().uppercase()
            if (key.isNotEmpty()) seen.add(key)
        }
        return seen.toList()
    }

    fun parseJudgeAnswer(raw: String): Boolean? {
        return when (raw.trim().lowercase()) {
            "true", "1", "对", "正确", "yes", "是" -> true
            "false", "0", "错", "错误", "no", "否" -> false
            else -> null
        }
    }

    private fun jsonString(value: String): String = SyncJson.quote(value)

    fun grade(question: PracticeQuestion, raw: String): GradeResult {
        return when (question.type) {
            QuestionType.SINGLE, QuestionType.MULTI -> {
                val parsed = parseOptionKeys(raw)
                val keys = if (question.type == QuestionType.SINGLE) parsed.take(1) else parsed.sorted()
                val expected = question.answer.keys.map { it.trim().uppercase() }.sorted()
                val correct = keys.isNotEmpty() && keys.size == expected.size && keys.indices.all { keys[it] == expected[it] }
                GradeResult(correct, "{\"keys\":[${keys.joinToString(",") { jsonString(it) }}]}", keys.joinToString(","))
            }
            QuestionType.JUDGE -> {
                val value = parseJudgeAnswer(raw)
                val rendered = if (value == null) "null" else value.toString()
                GradeResult(value != null && value == question.answer.bool, "{\"bool\":$rendered}", value?.toString() ?: "")
            }
            QuestionType.CASE -> {
                val reference = raw.trim()
                GradeResult(false, "{\"reference\":${jsonString(reference)}}", reference)
            }
        }
    }

    /** 主观题按 0..1 自评：>= 0.6 记为掌握（与桌面模考 selfScore 判分一致）。 */
    fun gradeCaseSelf(question: PracticeQuestion, raw: String, selfScore: Double?): GradeResult {
        val base = grade(question, raw)
        if (question.type != QuestionType.CASE || selfScore == null) return base
        val clamped = selfScore.coerceIn(0.0, 1.0)
        return GradeResult(clamped >= 0.6, base.responseJson, base.normalized)
    }
}

/** 极小的 JSON 字符串转义（与桌面 Go 编码口径对齐：控制字符/引号/反斜杠）。 */
internal object SyncJson {
    fun quote(value: String): String {
        val out = StringBuilder(value.length + 2)
        out.append('"')
        for (ch in value) {
            when (ch) {
                '"' -> out.append("\\\"")
                '\\' -> out.append("\\\\")
                '\n' -> out.append("\\n")
                '\r' -> out.append("\\r")
                '\t' -> out.append("\\t")
                else -> {
                    if (ch.code < 0x20) {
                        out.append("\\u").append(ch.code.toString(16).padStart(4, '0'))
                    } else {
                        out.append(ch)
                    }
                }
            }
        }
        out.append('"')
        return out.toString()
    }
}
