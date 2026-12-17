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

            // 外部（同步）题目按给定 id 导入，重复导入跳过且不覆盖已有作答。
            val remote = com.knowflick.app.domain.PracticeQuestion(
                id = "sync-q-9",
                type = QuestionType.JUDGE,
                stem = "同步判断题",
                answer = PracticeAnswer(bool = false),
            )
            val imported = store.importQuestion(remote).getOrThrow()
            assertEquals(3, imported.questions.size)
            assertEquals("同步判断题", imported.questions.last().stem)
            assertTrue(store.importQuestion(remote).getOrThrow().questions.size == 3)
            val (_, wrongOnRemote) = store.recordAttempt(imported, "sync-q-9", "对", answeredAt = 35).getOrThrow()
            assertFalse(wrongOnRemote.correct)
            store.importQuestion(remote).getOrThrow()
            assertEquals(1, store.load().getOrThrow().attemptsFor("sync-q-9"))

            // 覆盖已有题目内容（桌面改过本机推上去的题）：作答记录保留。
            val updated = store.updateQuestion(remote.copy(stem = "桌面改过的题干")).getOrThrow()
            assertEquals("桌面改过的题干", updated.questions.last().stem)
            assertEquals(1, updated.attemptsFor("sync-q-9"))
            assertTrue(store.updateQuestion(remote.copy(id = "sync-q-404")).isFailure)

            // 外部（同步）作答：不可变事件，同题同时刻不重复追加。
            val synced = PracticeStore.Attempt("sync-q-9", "{\"bool\":true}", true, null, 900)
            assertEquals(2, store.importAttempt(synced).getOrThrow().attemptsFor("sync-q-9"))
            assertEquals(2, store.importAttempt(synced).getOrThrow().attemptsFor("sync-q-9"))
            assertTrue(store.importAttempt(synced.copy(questionId = " ")).isFailure)

            // 重新打开实例共享同一 SQLite 文件。
            val reopened = SqlitePracticeStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow()
            assertEquals(3, reopened.questions.size)
            assertEquals(5, reopened.attempts.size)
        } finally {
            context.deleteDatabase(SqlitePracticeStore.DB_NAME)
        }
    }
}
