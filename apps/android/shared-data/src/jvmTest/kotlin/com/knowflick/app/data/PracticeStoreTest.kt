package com.knowflick.app.data

import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionType
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PracticeStoreTest {

    private fun tempDir(): File = File.createTempFile("practice-store", "").apply { delete(); mkdirs() }

    @Test
    fun emptyStoreLoadsEmptySnapshot() {
        val store = PracticeStore(tempDir())
        val snapshot = store.load().getOrThrow()
        assertTrue(snapshot.questions.isEmpty())
        assertTrue(snapshot.attempts.isEmpty())
        assertTrue(snapshot.wrongIds.isEmpty())
    }

    @Test
    fun addQuestionAssignsIdsAndPersistsAllTypes() {
        val dir = tempDir()
        val store = PracticeStore(dir)
        val base = PracticeStore.Snapshot()

        val (s1, judge) = store.addQuestion(
            base, QuestionType.JUDGE, " 水的沸点是 100℃ ",
            answer = PracticeAnswer(bool = true),
        ).getOrThrow()
        assertEquals("q-1", judge.id)
        assertEquals("水的沸点是 100℃", judge.stem)
        assertEquals(true, judge.answer.bool)

        val (s2, single) = store.addQuestion(
            s1, QuestionType.SINGLE, "单选",
            options = listOf("A. 甲", "B. 乙"),
            answer = PracticeAnswer(keys = listOf("b")),
        ).getOrThrow()
        assertEquals("q-2", single.id)
        assertEquals(listOf("B"), single.answer.keys)

        val (s3, multi) = store.addQuestion(
            s2, QuestionType.MULTI, "多选",
            options = listOf("A. 甲", "B. 乙", "C. 丙"),
            answer = PracticeAnswer(keys = listOf("c", "a")),
        ).getOrThrow()
        assertEquals("q-3", multi.id)

        val (s4, case) = store.addQuestion(
            s3, QuestionType.CASE, "主观题",
            answer = PracticeAnswer(reference = " 采分点 "),
        ).getOrThrow()
        assertEquals("q-4", case.id)
        assertEquals("采分点", case.answer.reference)

        val reloaded = PracticeStore(dir).load().getOrThrow()
        assertEquals(listOf("q-1", "q-2", "q-3", "q-4"), reloaded.questions.map { it.id })
        assertEquals(QuestionType.MULTI, reloaded.questions[2].type)
        assertEquals(s4.questions, reloaded.questions)
    }

    @Test
    fun importQuestionPreservesIdSkipsDuplicatesAndKeepsAttempts() {
        val dir = tempDir()
        val store = PracticeStore(dir)
        val remote = PracticeQuestion(
            id = "sync-q-1",
            type = QuestionType.SINGLE,
            stem = "同步来的题目",
            options = listOf("A. 甲", "B. 乙"),
            answer = PracticeAnswer(keys = listOf("A")),
        )
        val imported = store.importQuestion(remote).getOrThrow()
        assertEquals(listOf("sync-q-1"), imported.questions.map { it.id })
        assertEquals("同步来的题目", imported.questions.single().stem)

        // 重复导入幂等；本地新题 id 也不与同步前缀冲突。
        val again = store.importQuestion(remote).getOrThrow()
        assertEquals(1, again.questions.size)
        val (withLocal, local) = store.addQuestion(again, QuestionType.JUDGE, "本地判断", answer = PracticeAnswer(bool = true)).getOrThrow()
        assertEquals("q-1", local.id)

        val (graded, result) = store.recordAttempt(withLocal, "sync-q-1", "B", answeredAt = 5).getOrThrow()
        assertFalse(result.correct)
        assertEquals(setOf("sync-q-1"), graded.wrongIds)

        // 再次导入不覆盖已有作答。
        val afterReimport = store.importQuestion(remote).getOrThrow()
        assertEquals(1, afterReimport.attemptsFor("sync-q-1"))
        assertEquals(setOf("sync-q-1"), store.load().getOrThrow().wrongIds)

        assertTrue(store.importQuestion(remote.copy(id = " ")).isFailure)
        assertTrue(store.importQuestion(remote.copy(id = "sync-q-2", stem = " ")).isFailure)
    }

    @Test
    fun updateQuestionReplacesContentAndKeepsAttempts() {
        val store = PracticeStore(tempDir())
        val (withQuestion, question) = store.addQuestion(
            PracticeStore.Snapshot(), QuestionType.SINGLE, "旧题干",
            options = listOf("甲", "乙"),
            answer = PracticeAnswer(keys = listOf("A")),
        ).getOrThrow()
        val (graded, _) = store.recordAttempt(withQuestion, question.id, "A", answeredAt = 7).getOrThrow()
        assertTrue(graded.wrongIds.isEmpty())

        val updated = store.updateQuestion(
            question.copy(stem = "新题干", answer = PracticeAnswer(keys = listOf("B"))),
        ).getOrThrow()
        assertEquals("新题干", updated.questions.single().stem)
        assertEquals(listOf("B"), updated.questions.single().answer.keys)
        // 作答记录不动：旧作答仍算这题的最近一次。
        assertEquals(1, updated.attemptsFor(question.id))

        assertTrue(store.updateQuestion(question.copy(id = "q-999")).isFailure)
        assertTrue(store.updateQuestion(question.copy(stem = " ")).isFailure)
        assertEquals("新题干", store.load().getOrThrow().questions.single().stem)
    }

    @Test
    fun importAttemptIsImmutableAndSkipsDuplicates() {
        val store = PracticeStore(tempDir())
        val (withQuestion, question) = store.addQuestion(
            PracticeStore.Snapshot(), QuestionType.JUDGE, "判断题",
            answer = PracticeAnswer(bool = true),
        ).getOrThrow()
        val remote = PracticeStore.Attempt(question.id, "{\"bool\":true}", true, null, 1234)
        val imported = store.importAttempt(remote).getOrThrow()
        assertEquals(1, imported.attempts.size)
        // 同题同时刻视为同一条事件，不重复追加。
        val again = store.importAttempt(remote).getOrThrow()
        assertEquals(1, again.attempts.size)
        // 不同时刻是另一条事件。
        val second = store.importAttempt(remote.copy(answeredAt = 5678, correct = false)).getOrThrow()
        assertEquals(2, second.attempts.size)
        assertEquals(setOf(question.id), second.wrongIds)
        assertTrue(store.importAttempt(remote.copy(questionId = " ")).isFailure)
        assertEquals(2, store.load().getOrThrow().attempts.size)
    }

    @Test
    fun addQuestionRejectsInvalidInput() {
        val store = PracticeStore(tempDir())
        assertTrue(store.addQuestion(PracticeStore.Snapshot(), QuestionType.JUDGE, "  ").isFailure)
        assertTrue(store.addQuestion(PracticeStore.Snapshot(), QuestionType.JUDGE, "判断").isFailure)
        assertTrue(
            store.addQuestion(
                PracticeStore.Snapshot(), QuestionType.SINGLE, "单选",
                options = listOf("A. 甲"),
                answer = PracticeAnswer(keys = listOf("A")),
            ).isFailure,
        )
        assertTrue(
            store.addQuestion(
                PracticeStore.Snapshot(), QuestionType.SINGLE, "单选",
                options = listOf("A. 甲", "B. 乙"),
                answer = PracticeAnswer(),
            ).isFailure,
        )
        assertTrue(store.load().getOrThrow().questions.isEmpty())
    }

    @Test
    fun recordAttemptGradesAndTracksWrongBook() {
        val dir = tempDir()
        val store = PracticeStore(dir)
        val (s1, judge) = store.addQuestion(
            PracticeStore.Snapshot(), QuestionType.JUDGE, "判断",
            answer = PracticeAnswer(bool = true),
        ).getOrThrow()

        val (s2, wrong) = store.recordAttempt(s1, judge.id, "错", answeredAt = 100L).getOrThrow()
        assertFalse(wrong.correct)
        assertEquals(setOf(judge.id), s2.wrongIds)
        assertEquals(1, s2.attemptsFor(judge.id))
        assertEquals(0, s2.correctCountFor(judge.id))

        val (s3, right) = store.recordAttempt(s2, judge.id, "正确", answeredAt = 200L).getOrThrow()
        assertTrue(right.correct)
        assertEquals("最近一次答对后应移出错题本", emptySet<String>(), s3.wrongIds)
        assertEquals(2, s3.attemptsFor(judge.id))
        assertEquals(1, s3.correctCountFor(judge.id))

        val (s4, _) = store.recordAttempt(s3, judge.id, "错", answeredAt = 300L).getOrThrow()
        assertEquals(setOf(judge.id), s4.wrongIds)

        val reloaded = PracticeStore(dir).load().getOrThrow()
        assertEquals(3, reloaded.attempts.size)
        assertEquals(setOf(judge.id), reloaded.wrongIds)
        assertEquals(300L, reloaded.attempts.last().answeredAt)
    }

    @Test
    fun recordAttemptStoresSelfScoreAndRejectsUnknownQuestion() {
        val store = PracticeStore(tempDir())
        val (s1, case) = store.addQuestion(
            PracticeStore.Snapshot(), QuestionType.CASE, "主观题",
            answer = PracticeAnswer(reference = "要点"),
        ).getOrThrow()
        val (s2, graded) = store.recordAttempt(s1, case.id, "我的回答", selfScore = 1.5, answeredAt = 9L).getOrThrow()
        assertTrue(graded.correct)
        assertEquals(1.0, s2.attempts.last().selfScore)
        assertTrue(s2.attempts.last().correct)

        assertTrue(store.recordAttempt(s2, "q-999", "x", answeredAt = 10L).isFailure)
    }

    @Test
    fun corruptFileFailsInsteadOfLookingEmpty() {
        val dir = tempDir()
        File(dir, PracticeStore.FILE_NAME).writeText("{not-json")
        val result = PracticeStore(dir).load()
        assertTrue(result.isFailure)
        assertEquals(PracticeStore.CORRUPT_MESSAGE, result.exceptionOrNull()?.message)

        val badType = File(dir, PracticeStore.FILE_NAME)
        badType.writeText("{\"questions\":[{\"id\":\"q-1\",\"type\":\"essay\",\"stem\":\"x\"}]}")
        assertTrue(PracticeStore(dir).load().isFailure)
    }

    @Test
    fun saveOverwritesExistingFileAtomically() {
        val dir = tempDir()
        val store = PracticeStore(dir)
        val (s1, _) = store.addQuestion(
            PracticeStore.Snapshot(), QuestionType.JUDGE, "第一版",
            answer = PracticeAnswer(bool = false),
        ).getOrThrow()
        val (s2, _) = store.addQuestion(s1, QuestionType.JUDGE, "第二版", answer = PracticeAnswer(bool = true)).getOrThrow()
        store.save(s2).getOrThrow()
        val reloaded = PracticeStore(dir).load().getOrThrow()
        assertEquals(2, reloaded.questions.size)
        assertEquals("第二版", reloaded.questions.last().stem)
        assertEquals(false, reloaded.questions.first().answer.bool)
        assertFalse(File(dir, PracticeStore.FILE_NAME + ".tmp").exists())
    }
}
