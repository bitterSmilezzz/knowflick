package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.QuestionType
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqlitePracticeStoreTest {

    @Test
    fun migratesLegacyJsonGradesAndTracksWrongBook() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqlitePracticeStore.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-practice-${System.nanoTime()}").apply { mkdirs() }
            val legacy = PracticeStore(legacyDir)
            val (s1, oldQuestion) = legacy.addQuestion(
                PracticeStore.Snapshot(), QuestionType.JUDGE, "旧判断题",
                answer = PracticeAnswer(bool = true),
            ).getOrThrow()
            legacy.recordAttempt(s1, oldQuestion.id, "对", answeredAt = 10).getOrThrow()

            val store = SqlitePracticeStore(context, legacyDir)
            val migrated = store.load().getOrThrow()
            assertEquals(1, migrated.questions.size)
            assertEquals("旧判断题", migrated.questions.single().stem)
            assertEquals(1, migrated.attempts.size)
            assertTrue(migrated.wrongIds.isEmpty())

            val (withQuestion, question) = store.addQuestion(
                migrated, QuestionType.JUDGE, "新判断题",
                answer = PracticeAnswer(bool = false),
            ).getOrThrow()
            assertEquals("q-2", question.id)
            assertEquals(2, withQuestion.questions.size)

            val (afterWrong, wrongResult) = store.recordAttempt(withQuestion, question.id, "对", answeredAt = 20).getOrThrow()
            assertFalse(wrongResult.correct)
            assertEquals(setOf(question.id), afterWrong.wrongIds)
            val (_, rightResult) = store.recordAttempt(afterWrong, question.id, "错", answeredAt = 30).getOrThrow()
            assertTrue(rightResult.correct)
            // 不存在的题目失败。
            assertTrue(store.recordAttempt(withQuestion, "q-999", "x", answeredAt = 40).isFailure)

            // 重新打开实例共享同一 SQLite 文件。
            val reopened = SqlitePracticeStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow()
            assertEquals(2, reopened.questions.size)
            assertEquals(3, reopened.attempts.size)
        } finally {
            context.deleteDatabase(SqlitePracticeStore.DB_NAME)
        }
    }
}
