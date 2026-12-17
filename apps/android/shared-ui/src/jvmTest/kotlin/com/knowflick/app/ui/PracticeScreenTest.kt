package com.knowflick.app.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.runComposeUiTest
import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionGrader
import com.knowflick.app.domain.QuestionType
import kotlin.test.Test

class PracticeScreenTest {

    @OptIn(ExperimentalTestApi::class)
    @Test
    fun createsJudgeQuestionAndTracksWrongAnswer() = runComposeUiTest {
        var questions by mutableStateOf<List<PracticeQuestion>>(emptyList())
        var wrongIds by mutableStateOf<Set<String>>(emptySet())
        var answered by mutableStateOf(0)
        var submittedRaw: String? = null

        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                PracticeScreen(
                    questions = questions,
                    wrongIds = wrongIds,
                    answeredCount = answered,
                    onAnswer = { question, raw, selfScore ->
                        submittedRaw = raw
                        val graded = QuestionGrader.gradeCaseSelf(question, raw, selfScore)
                        answered += 1
                        wrongIds = if (graded.correct) wrongIds - question.id else wrongIds + question.id
                        graded
                    },
                    onCreateJudge = { stem, correct ->
                        questions = questions + PracticeQuestion(
                            id = "q-${questions.size + 1}",
                            type = QuestionType.JUDGE,
                            stem = stem.trim(),
                            answer = PracticeAnswer(bool = correct),
                        )
                        true
                    },
                    onExit = {},
                )
            }
        }

        onNodeWithText("题库里还没有题目").assertExists()
        onNodeWithText("新建判断题").performClick()
        onNodeWithText("输入题干…").performTextInput("地球是圆的")
        onNodeWithText("对").performClick()
        onNodeWithText("创建").performClick()
        waitForIdle()

        onNodeWithText("地球是圆的").assertExists()
        onNodeWithText("错").performClick()
        onNodeWithText("提交答案").performClick()
        waitForIdle()

        assert(submittedRaw == "错")
        onNodeWithText("回答错误").assertExists()
        onNodeWithText("正确答案：对").assertExists()
        onNodeWithText("错题 1").assertExists()
        onNodeWithText("已作答 1 次").assertExists()
    }
}
