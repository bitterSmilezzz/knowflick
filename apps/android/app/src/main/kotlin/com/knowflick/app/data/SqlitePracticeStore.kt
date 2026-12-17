package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.knowflick.app.domain.GradeResult
import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionGrader
import com.knowflick.app.domain.QuestionType
import java.io.File
import org.json.JSONArray

/**
 * Android 本地存储 SQLite 化第二步：题库练习从 JSON 迁到 SQLite。
 *
 * 表 `practice_questions` 与 `practice_attempts`；首次启动表为空时自动导入旧的
 * `store/practice.json`（导入失败不删旧文件）。校验/ID 分配/判分口径与 JSON 版共用。
 */
class SqlitePracticeStore(
    context: Context,
    private val legacyDir: File,
) : PracticeSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS practice_questions (
                    id TEXT PRIMARY KEY,
                    type TEXT NOT NULL,
                    stem TEXT NOT NULL,
                    options_json TEXT NOT NULL,
                    answer_keys_json TEXT NOT NULL,
                    answer_bool INTEGER,
                    answer_reference TEXT NOT NULL
                )""",
            )
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS practice_attempts (
                    seq INTEGER PRIMARY KEY AUTOINCREMENT,
                    question_id TEXT NOT NULL,
                    response_json TEXT NOT NULL,
                    correct INTEGER NOT NULL,
                    self_score REAL,
                    answered_at INTEGER NOT NULL
                )""",
            )
        }

        override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit
    }

    init {
        migrateLegacyJsonIfNeeded()
    }

    private fun encodeArray(values: List<String>): String {
        val array = JSONArray()
        for (value in values) array.put(value)
        return array.toString()
    }

    private fun decodeArray(raw: String): List<String> {
        val array = JSONArray(raw)
        return (0 until array.length()).mapNotNull { index -> array.optString(index).takeIf { it.isNotEmpty() || raw.contains("\"\"") } }
    }

    private fun migrateLegacyJsonIfNeeded() {
        try {
            val db = helper.writableDatabase
            val count = db.rawQuery("SELECT COUNT(*) FROM practice_questions", null).use { cursor ->
                if (cursor.moveToFirst()) cursor.getInt(0) else 0
            }
            if (count > 0) return
            val legacy = PracticeStore(legacyDir).load().getOrNull() ?: return
            if (legacy.questions.isEmpty() && legacy.attempts.isEmpty()) return
            db.beginTransaction()
            try {
                for (question in legacy.questions) {
                    insertQuestion(db, question)
                }
                for (attempt in legacy.attempts) {
                    val values = ContentValues().apply {
                        put("question_id", attempt.questionId)
                        put("response_json", attempt.responseJson)
                        put("correct", if (attempt.correct) 1 else 0)
                        attempt.selfScore?.let { put("self_score", it) }
                        put("answered_at", attempt.answeredAt)
                    }
                    db.insertOrThrow("practice_attempts", null, values)
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在，后续写入会重新开始积累。
        }
    }

    private fun insertQuestion(db: SQLiteDatabase, question: PracticeQuestion) {
        val values = ContentValues().apply {
            put("id", question.id)
            put("type", question.type.wire)
            put("stem", question.stem)
            put("options_json", encodeArray(question.options))
            put("answer_keys_json", encodeArray(question.answer.keys))
            question.answer.bool?.let { put("answer_bool", if (it) 1 else 0) }
            put("answer_reference", question.answer.reference)
        }
        db.insertOrThrow("practice_questions", null, values)
    }

    @Synchronized
    override fun load(): Result<PracticeStore.Snapshot> {
        return try {
            val db = helper.readableDatabase
            val questions = ArrayList<PracticeQuestion>()
            db.rawQuery(
                "SELECT id, type, stem, options_json, answer_keys_json, answer_bool, answer_reference FROM practice_questions ORDER BY rowid",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) {
                    val type = QuestionType.entries.firstOrNull { it.wire == cursor.getString(1) }
                        ?: return Result.failure(IllegalStateException("题库 SQLite 读取失败：未知题型 ${cursor.getString(1)}"))
                    val bool = if (cursor.isNull(5)) null else cursor.getInt(5) != 0
                    questions.add(
                        PracticeQuestion(
                            id = cursor.getString(0),
                            type = type,
                            stem = cursor.getString(2),
                            options = decodeArray(cursor.getString(3)),
                            answer = PracticeAnswer(
                                keys = decodeArray(cursor.getString(4)),
                                bool = bool,
                                reference = cursor.getString(6),
                            ),
                        ),
                    )
                }
            }
            val attempts = ArrayList<PracticeStore.Attempt>()
            db.rawQuery(
                "SELECT question_id, response_json, correct, self_score, answered_at FROM practice_attempts ORDER BY seq",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) {
                    attempts.add(
                        PracticeStore.Attempt(
                            questionId = cursor.getString(0),
                            responseJson = cursor.getString(1),
                            correct = cursor.getInt(2) != 0,
                            selfScore = if (cursor.isNull(3)) null else cursor.getDouble(3),
                            answeredAt = cursor.getLong(4),
                        ),
                    )
                }
            }
            Result.success(PracticeStore.Snapshot(questions = questions, attempts = attempts))
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun addQuestion(
        snapshot: PracticeStore.Snapshot,
        type: QuestionType,
        stem: String,
        options: List<String>,
        answer: PracticeAnswer,
    ): Result<Pair<PracticeStore.Snapshot, PracticeQuestion>> {
        val validated = PracticeStore.validateQuestion(type, stem, options, answer).getOrElse { return Result.failure(it) }
        val question = PracticeQuestion(
            id = PracticeStore.nextQuestionId(snapshot),
            type = type,
            stem = validated.stem,
            options = validated.options,
            answer = validated.answer,
        )
        return try {
            insertQuestion(helper.writableDatabase, question)
            val updated = load().getOrElse { return Result.failure(it) }
            Result.success(updated to question)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun recordAttempt(
        snapshot: PracticeStore.Snapshot,
        questionId: String,
        raw: String,
        selfScore: Double?,
        answeredAt: Long,
    ): Result<Pair<PracticeStore.Snapshot, GradeResult>> {
        val question = snapshot.questions.firstOrNull { it.id == questionId }
            ?: return Result.failure(IllegalArgumentException("题目不存在：$questionId"))
        val graded = QuestionGrader.gradeCaseSelf(question, raw, selfScore)
        return try {
            val values = ContentValues().apply {
                put("question_id", questionId)
                put("response_json", graded.responseJson)
                put("correct", if (graded.correct) 1 else 0)
                selfScore?.let { put("self_score", it.coerceIn(0.0, 1.0)) }
                put("answered_at", answeredAt)
            }
            helper.writableDatabase.insertOrThrow("practice_attempts", null, values)
            val updated = load().getOrElse { return Result.failure(it) }
            Result.success(updated to graded)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun importQuestion(question: PracticeQuestion): Result<PracticeStore.Snapshot> {
        if (question.id.isBlank() || question.stem.isBlank()) {
            return Result.failure(IllegalArgumentException("导入题目缺少标识或题干"))
        }
        return try {
            val exists = helper.readableDatabase.rawQuery(
                "SELECT 1 FROM practice_questions WHERE id = ? LIMIT 1", arrayOf(question.id),
            ).use { cursor -> cursor.moveToFirst() }
            if (!exists) {
                insertQuestion(helper.writableDatabase, question)
            }
            load()
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun updateQuestion(question: PracticeQuestion): Result<PracticeStore.Snapshot> {
        if (question.id.isBlank() || question.stem.isBlank()) {
            return Result.failure(IllegalArgumentException("导入题目缺少标识或题干"))
        }
        return try {
            val db = helper.writableDatabase
            val values = ContentValues().apply {
                put("type", question.type.wire)
                put("stem", question.stem)
                put("options_json", encodeArray(question.options))
                put("answer_keys_json", encodeArray(question.answer.keys))
                val answerBool = question.answer.bool
                if (answerBool == null) putNull("answer_bool") else put("answer_bool", if (answerBool) 1 else 0)
                put("answer_reference", question.answer.reference)
            }
            val rows = db.update("practice_questions", values, "id = ?", arrayOf(question.id))
            if (rows == 0) return Result.failure(IllegalArgumentException("题目不存在：${question.id}"))
            load()
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun importAttempt(attempt: PracticeStore.Attempt): Result<PracticeStore.Snapshot> {
        if (attempt.questionId.isBlank()) {
            return Result.failure(IllegalArgumentException("作答缺少题目标识"))
        }
        return try {
            val db = helper.writableDatabase
            val exists = db.rawQuery(
                "SELECT 1 FROM practice_attempts WHERE question_id = ? AND answered_at = ? LIMIT 1",
                arrayOf(attempt.questionId, attempt.answeredAt.toString()),
            ).use { cursor -> cursor.moveToFirst() }
            if (!exists) {
                val values = ContentValues().apply {
                    put("question_id", attempt.questionId)
                    put("response_json", attempt.responseJson)
                    put("correct", if (attempt.correct) 1 else 0)
                    attempt.selfScore?.let { put("self_score", it) }
                    put("answered_at", attempt.answeredAt)
                }
                db.insertOrThrow("practice_attempts", null, values)
            }
            load()
        } catch (error: Exception) {
            Result.failure(IllegalStateException("题库 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    companion object {
        const val DB_NAME = "practice.db"
        const val DB_VERSION = 1
    }
}
