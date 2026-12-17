package com.knowflick.app.data

import com.knowflick.app.domain.GradeResult
import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionGrader
import com.knowflick.app.domain.QuestionType
import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject

/**
 * 安卓侧题库练习的本机存储（D-01 第二阶段：只读/练习）。
 *
 * 桌面以 SQLite 存题库与作答；Android 当前阶段先用单个 JSON 文件承载题目与作答记录，
 * 判分口径与桌面一致（复用 :domain 的 [QuestionGrader]）。文件损坏时返回失败而不是空表，
 * 避免「读不出来」被误显示成「没有题目」。
 */
class PracticeStore(private val baseDir: File) : PracticeSink {

    init {
        baseDir.mkdirs()
    }

    data class Attempt(
        val questionId: String,
        val responseJson: String,
        val correct: Boolean,
        val selfScore: Double?,
        val answeredAt: Long,
    )

    data class Snapshot(
        val questions: List<PracticeQuestion> = emptyList(),
        val attempts: List<Attempt> = emptyList(),
    ) {
        /** 错题本：每道题只看最近一次作答，最近一次答错的题目才算当前错题。 */
        val wrongIds: Set<String>
            get() {
                val latest = LinkedHashMap<String, Boolean>()
                for (attempt in attempts) {
                    latest[attempt.questionId] = attempt.correct
                }
                return latest.filterValues { !it }.keys.toSet()
            }

        fun attemptsFor(questionId: String): Int = attempts.count { it.questionId == questionId }

        fun correctCountFor(questionId: String): Int =
            attempts.count { it.questionId == questionId && it.correct }
    }

    private val file: File get() = File(baseDir, FILE_NAME)

    @Synchronized
    override fun load(): Result<Snapshot> {
        if (!file.exists()) return Result.success(Snapshot())
        return try {
            val root = Json.parseToJsonElement(file.readText()) as? JsonObject
                ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            val rawQuestions = root["questions"] as? JsonArray ?: JsonArray(emptyList())
            val questions = mutableListOf<PracticeQuestion>()
            for (element in rawQuestions) {
                val obj = element as? JsonObject
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val id = textOf(obj["id"])
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val type = QuestionType.entries.firstOrNull { it.wire == textOf(obj["type"]) }
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val stem = textOf(obj["stem"]) ?: ""
                val options = (obj["options"] as? JsonArray)?.mapNotNull { textOf(it) } ?: emptyList()
                val answerObj = obj["answer"] as? JsonObject
                val keys = (answerObj?.get("keys") as? JsonArray)?.mapNotNull { textOf(it) } ?: emptyList()
                val bool = (answerObj?.get("bool") as? JsonPrimitive)?.booleanOrNull
                val reference = textOf(answerObj?.get("reference")) ?: ""
                questions.add(
                    PracticeQuestion(
                        id = id,
                        type = type,
                        stem = stem,
                        options = options,
                        answer = PracticeAnswer(keys = keys, bool = bool, reference = reference),
                    ),
                )
            }
            val rawAttempts = root["attempts"] as? JsonArray ?: JsonArray(emptyList())
            val attempts = mutableListOf<Attempt>()
            for (element in rawAttempts) {
                val obj = element as? JsonObject
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                val questionId = textOf(obj["questionId"])
                    ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
                attempts.add(
                    Attempt(
                        questionId = questionId,
                        responseJson = textOf(obj["responseJson"]) ?: "",
                        correct = textOf(obj["correct"])?.toBoolean() ?: false,
                        selfScore = doubleOf(obj["selfScore"]),
                        answeredAt = longOf(obj["answeredAt"]) ?: 0L,
                    ),
                )
            }
            Result.success(Snapshot(questions = questions, attempts = attempts))
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    @Synchronized
    fun save(snapshot: Snapshot): Result<Unit> {
        val payload = buildJsonObject {
            put("version", JsonPrimitive(FILE_VERSION))
            put("questions", buildJsonArray {
                for (question in snapshot.questions) {
                    add(buildJsonObject {
                        put("id", JsonPrimitive(question.id))
                        put("type", JsonPrimitive(question.type.wire))
                        put("stem", JsonPrimitive(question.stem))
                        put("options", buildJsonArray { question.options.forEach { add(JsonPrimitive(it)) } })
                        put("answer", buildJsonObject {
                            put("keys", buildJsonArray {
                                question.answer.keys.forEach { add(JsonPrimitive(it)) }
                            })
                            question.answer.bool?.let { put("bool", JsonPrimitive(it)) }
                            put("reference", JsonPrimitive(question.answer.reference))
                        })
                    })
                }
            })
            put("attempts", buildJsonArray {
                for (attempt in snapshot.attempts) {
                    add(buildJsonObject {
                        put("questionId", JsonPrimitive(attempt.questionId))
                        put("responseJson", JsonPrimitive(attempt.responseJson))
                        put("correct", JsonPrimitive(attempt.correct))
                        attempt.selfScore?.let { put("selfScore", JsonPrimitive(it)) }
                        put("answeredAt", JsonPrimitive(attempt.answeredAt))
                    })
                }
            })
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            if (AtomicFiles.replace(temp, file)) {
                Result.success(Unit)
            } else {
                Result.failure(IllegalStateException(WRITE_MESSAGE))
            }
        } catch (_: Exception) {
            temp.delete()
            Result.failure(IllegalStateException(WRITE_MESSAGE))
        }
    }

    /** 新建一道题并落盘：返回新快照与实际分配的题目（ID 形如 `q-1`）。 */
    @Synchronized
    override fun addQuestion(
        snapshot: Snapshot,
        type: QuestionType,
        stem: String,
        options: List<String>,
        answer: PracticeAnswer,
    ): Result<Pair<Snapshot, PracticeQuestion>> {
        val validated = validateQuestion(type, stem, options, answer).getOrElse { return Result.failure(it) }
        val question = PracticeQuestion(
            id = nextQuestionId(snapshot),
            type = type,
            stem = validated.stem,
            options = validated.options,
            answer = validated.answer,
        )
        val updated = snapshot.copy(questions = snapshot.questions + question)
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated to question)
    }

    /** 判分并记录一次作答；题目必须存在于快照中（不存在时失败，避免写入悬空作答）。 */
    @Synchronized
    override fun recordAttempt(
        snapshot: Snapshot,
        questionId: String,
        raw: String,
        selfScore: Double?,
        answeredAt: Long,
    ): Result<Pair<Snapshot, GradeResult>> {
        val question = snapshot.questions.firstOrNull { it.id == questionId }
            ?: return Result.failure(IllegalArgumentException("题目不存在：$questionId"))
        val graded = QuestionGrader.gradeCaseSelf(question, raw, selfScore)
        val attempt = Attempt(
            questionId = questionId,
            responseJson = graded.responseJson,
            correct = graded.correct,
            selfScore = selfScore?.coerceIn(0.0, 1.0),
            answeredAt = answeredAt,
        )
        val updated = snapshot.copy(attempts = snapshot.attempts + attempt)
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated to graded)
    }


    @Synchronized
    override fun importQuestion(question: PracticeQuestion): Result<Snapshot> {
        if (question.id.isBlank() || question.stem.isBlank()) {
            return Result.failure(IllegalArgumentException("导入题目缺少标识或题干"))
        }
        val snapshot = load().getOrElse { return Result.failure(it) }
        if (snapshot.questions.any { it.id == question.id }) return Result.success(snapshot)
        val updated = snapshot.copy(questions = snapshot.questions + question)
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated)
    }

    @Synchronized
    override fun updateQuestion(question: PracticeQuestion): Result<Snapshot> {
        if (question.id.isBlank() || question.stem.isBlank()) {
            return Result.failure(IllegalArgumentException("导入题目缺少标识或题干"))
        }
        val snapshot = load().getOrElse { return Result.failure(it) }
        if (snapshot.questions.none { it.id == question.id }) {
            return Result.failure(IllegalArgumentException("题目不存在：${question.id}"))
        }
        val updated = snapshot.copy(
            questions = snapshot.questions.map { if (it.id == question.id) question else it },
        )
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated)
    }

    @Synchronized
    override fun importAttempt(attempt: Attempt): Result<Snapshot> {
        if (attempt.questionId.isBlank()) {
            return Result.failure(IllegalArgumentException("作答缺少题目标识"))
        }
        val snapshot = load().getOrElse { return Result.failure(it) }
        if (snapshot.attempts.any { it.questionId == attempt.questionId && it.answeredAt == attempt.answeredAt }) {
            return Result.success(snapshot)
        }
        val updated = snapshot.copy(attempts = snapshot.attempts + attempt)
        val saved = save(updated)
        if (saved.isFailure) return Result.failure(saved.exceptionOrNull() ?: IllegalStateException(WRITE_MESSAGE))
        return Result.success(updated)
    }

    private fun longOf(element: JsonElement?): Long? {
        val primitive = element as? JsonPrimitive ?: return null
        return primitive.content.toLongOrNull()
    }

    private fun doubleOf(element: JsonElement?): Double? {
        val primitive = element as? JsonPrimitive ?: return null
        return primitive.content.toDoubleOrNull()
    }

    private fun textOf(element: JsonElement?): String? {
        val primitive = element as? JsonPrimitive ?: return null
        return primitive.content
    }

    data class ValidatedQuestion(
        val stem: String,
        val options: List<String>,
        val answer: PracticeAnswer,
    )

    companion object {
        fun validateQuestion(
            type: QuestionType,
            stem: String,
            options: List<String>,
            answer: PracticeAnswer,
        ): Result<ValidatedQuestion> {
            val trimmedStem = stem.trim()
            if (trimmedStem.isEmpty()) return Result.failure(IllegalArgumentException("题干不能为空"))
            val normalizedOptions: List<String>
            val normalized: PracticeAnswer
            when (type) {
                QuestionType.SINGLE, QuestionType.MULTI -> {
                    val opts = options.map { it.trim() }
                    if (opts.size < 2 || opts.any { it.isEmpty() }) {
                        return Result.failure(IllegalArgumentException("选择题至少需要两个非空选项"))
                    }
                    val keys = QuestionGrader.parseOptionKeys(answer.keys.joinToString(","))
                    if (keys.isEmpty()) return Result.failure(IllegalArgumentException("选择题必须设置答案"))
                    normalizedOptions = opts
                    normalized = answer.copy(keys = keys, bool = null, reference = "")
                }
                QuestionType.JUDGE -> {
                    val bool = answer.bool
                        ?: return Result.failure(IllegalArgumentException("判断题必须设置正确答案"))
                    normalizedOptions = emptyList()
                    normalized = PracticeAnswer(keys = emptyList(), bool = bool, reference = "")
                }
                QuestionType.CASE -> {
                    normalizedOptions = emptyList()
                    normalized = PracticeAnswer(keys = emptyList(), bool = null, reference = answer.reference.trim())
                }
            }
            return Result.success(ValidatedQuestion(trimmedStem, normalizedOptions, normalized))
        }

        fun nextQuestionId(snapshot: Snapshot): String {
            val used = snapshot.questions.map { it.id }.toSet()
            var max = 0
            for (id in used) {
                val n = id.removePrefix("q-").toIntOrNull() ?: continue
                if (n > max) max = n
            }
            var candidate = max + 1
            while (used.contains("q-$candidate")) candidate++
            return "q-$candidate"
        }

        const val FILE_NAME = "practice.json"
        const val FILE_VERSION = 1
        const val CORRUPT_MESSAGE = "题库练习文件损坏，已停止读写；请检查 store/practice.json。"
        const val WRITE_MESSAGE = "题库练习写入失败；本次改动可能没有保存。"
    }
}
