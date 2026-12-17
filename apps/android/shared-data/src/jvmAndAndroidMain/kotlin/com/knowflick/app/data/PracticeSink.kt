package com.knowflick.app.data

import com.knowflick.app.domain.GradeResult
import com.knowflick.app.domain.PracticeAnswer
import com.knowflick.app.domain.PracticeQuestion
import com.knowflick.app.domain.QuestionType

/** 题库练习存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface PracticeSink {
    fun load(): Result<PracticeStore.Snapshot>
    fun addQuestion(
        snapshot: PracticeStore.Snapshot,
        type: QuestionType,
        stem: String,
        options: List<String> = emptyList(),
        answer: PracticeAnswer = PracticeAnswer(),
    ): Result<Pair<PracticeStore.Snapshot, PracticeQuestion>>
    fun recordAttempt(
        snapshot: PracticeStore.Snapshot,
        questionId: String,
        raw: String,
        selfScore: Double? = null,
        answeredAt: Long,
    ): Result<Pair<PracticeStore.Snapshot, GradeResult>>
    /** 导入外部（如桌面同步）题目：保留给定 id，已存在则跳过；不覆盖已有作答记录。 */
    fun importQuestion(question: PracticeQuestion): Result<PracticeStore.Snapshot>
    /** 覆盖已有题目的内容（id 必须已存在）；作答记录原样保留。 */
    fun updateQuestion(question: PracticeQuestion): Result<PracticeStore.Snapshot>
    /** 导入外部（如桌面同步）作答：不可变事件，同题同时刻的作答视为同一条，不重复追加。 */
    fun importAttempt(attempt: PracticeStore.Attempt): Result<PracticeStore.Snapshot>
}
