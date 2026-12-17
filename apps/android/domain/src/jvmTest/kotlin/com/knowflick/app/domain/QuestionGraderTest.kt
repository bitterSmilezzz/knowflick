package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class QuestionGraderTest {
    @Test
    fun parsesKeysAndJudgeAnswers() {
        assertEquals(listOf("A", "B", "C"), QuestionGrader.parseOptionKeys(" a, B，a  c "))
        assertEquals(emptyList(), QuestionGrader.parseOptionKeys(""))
        assertEquals(true, QuestionGrader.parseJudgeAnswer("对"))
        assertEquals(true, QuestionGrader.parseJudgeAnswer("TRUE"))
        assertEquals(false, QuestionGrader.parseJudgeAnswer("错"))
        assertEquals(null, QuestionGrader.parseJudgeAnswer("maybe"))
    }

    @Test
    fun gradesSingleMultiAndJudge() {
        val single = PracticeQuestion("q1", QuestionType.SINGLE, "单选", listOf("A", "B"), PracticeAnswer(keys = listOf("B")))
        assertEquals(GradeResult(true, "{\"keys\":[\"B\"]}", "B"), QuestionGrader.grade(single, "b"))
        assertFalse(QuestionGrader.grade(single, "A,B").correct)
        assertFalse(QuestionGrader.grade(single, "").correct)
        val multi = PracticeQuestion("q2", QuestionType.MULTI, "多选", listOf("A", "B", "C"), PracticeAnswer(keys = listOf("C", "A")))
        val gradedMulti = QuestionGrader.grade(multi, "c, a")
        assertTrue(gradedMulti.correct)
        assertEquals("A,C", gradedMulti.normalized)
        assertFalse(QuestionGrader.grade(multi, "A").correct)
        val judge = PracticeQuestion("q3", QuestionType.JUDGE, "判断", answer = PracticeAnswer(bool = true))
        assertEquals(GradeResult(true, "{\"bool\":true}", "true"), QuestionGrader.grade(judge, "对"))
        assertEquals(GradeResult(false, "{\"bool\":null}", ""), QuestionGrader.grade(judge, "maybe"))
    }

    @Test
    fun subjectiveUsesReferenceAndSelfScore() {
        val subjective = PracticeQuestion("q4", QuestionType.CASE, "主观题", answer = PracticeAnswer(reference = "采分点"))
        val base = QuestionGrader.grade(subjective, " 我的\"回答\"\n")
        assertEquals(false, base.correct)
        assertEquals("{\"reference\":\"我的\\\"回答\\\"\"}", base.responseJson)
        assertEquals(base, QuestionGrader.gradeCaseSelf(subjective, " 我的\"回答\"\n", null))
        assertTrue(QuestionGrader.gradeCaseSelf(subjective, "回答", 0.8).correct)
        assertFalse(QuestionGrader.gradeCaseSelf(subjective, "回答", 0.5).correct)
        assertTrue(QuestionGrader.gradeCaseSelf(subjective, "回答", 2.0).correct)
        assertFalse(QuestionGrader.gradeCaseSelf(subjective, "回答", -1.0).correct)
    }
}
