package com.knowflick.app.data

import com.knowflick.app.domain.QuestionGrader
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class SyncExtrasStoreTest {

    private fun tempDir(): File = File.createTempFile("sync-extras", "").apply { delete(); mkdirs() }

    @Test
    fun upsertsDisplayFieldsAndPersistsAcrossReload() {
        val dir = tempDir()
        val store = SyncExtrasStore(dir)
        store.upsert(
            SyncExtrasStore.KIND_QUESTION,
            "q-1",
            "{\"id\":\"q-1\",\"type\":\"single\",\"stem\":\"流动资产包括哪些？\",\"explanation\":\"一年内变现\"}",
            revision = 2,
            updatedAt = 100,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_FEED_SAVED,
            "f-1",
            "{\"id\":\"f-1\",\"title\":\"收藏的新闻\",\"summary\":\"摘要内容\",\"sourceTitle\":\"AI 观察\"}",
            revision = 1,
            updatedAt = 200,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_LEARNING_GOAL,
            "g-1",
            "{\"id\":\"g-1\",\"examName\":\"中级会计\",\"target\":\"一次通过\"}",
            revision = 1,
            updatedAt = 300,
        ).getOrThrow()

        val loaded = SyncExtrasStore(dir).load().getOrThrow()
        assertEquals(3, loaded.size)
        val question = loaded.first { it.kind == SyncExtrasStore.KIND_QUESTION }
        assertEquals("流动资产包括哪些？", question.title)
        assertEquals("单选题 · 一年内变现", question.summary)
        assertEquals(2L, question.revision)
        val feed = loaded.first { it.kind == SyncExtrasStore.KIND_FEED_SAVED }
        assertEquals("收藏的新闻", feed.title)
        assertEquals("AI 观察 · 摘要内容", feed.summary)
        val goal = loaded.first { it.kind == SyncExtrasStore.KIND_LEARNING_GOAL }
        assertEquals("中级会计", goal.title)
        assertEquals("一次通过", goal.summary)
    }

    @Test
    fun noteDraftsConvertSupportedKindsAndRejectOthers() {
        val store = SyncExtrasStore(tempDir())
        store.upsert(
            SyncExtrasStore.KIND_FEED_SAVED, "f-1",
            "{\"id\":\"f-1\",\"title\":\"收藏的新闻\",\"summary\":\"摘要内容\",\"sourceTitle\":\"AI 观察\",\"url\":\"https://example.com/a\"}",
            revision = 1, updatedAt = 10,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_NOTE_FRAGMENT, "frac-1",
            "{\"noteId\":\"frac-1\",\"site\":\"例子站\",\"intent\":\"参考\",\"sourceUrl\":\"https://example.com/b\"}",
            revision = 1, updatedAt = 11,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_ARTIFACT, "art-1",
            "{\"id\":\"art-1\",\"title\":\"周会纪要\",\"contentMarkdown\":\"## 结论\\n- 发布\"}",
            revision = 1, updatedAt = 12,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_TRANSCRIPT, "note-1",
            "{\"noteId\":\"note-1\",\"runs\":[{\"rev\":1}],\"segments\":[{\"startMs\":61000,\"text\":\"第一段\\n\"},{\"startMs\":125000,\"text\":\"第二段\"}]}",
            revision = 1, updatedAt = 13,
        ).getOrThrow()
        store.upsert(
            SyncExtrasStore.KIND_QUESTION, "q-1",
            "{\"id\":\"q-1\",\"type\":\"judge\",\"stem\":\"判断题\",\"answer\":{\"bool\":true}}",
            revision = 1, updatedAt = 14,
        ).getOrThrow()
        val items = store.load().getOrThrow()

        val feed = SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_FEED_SAVED })!!
        assertEquals("sync-note-feedsaved-f-1", feed.id)
        assertEquals("收藏的新闻", feed.title)
        assertTrue(feed.bodyMd.contains("摘要内容"))
        assertTrue(feed.bodyMd.contains("来源：AI 观察"))
        assertTrue(feed.bodyMd.contains("链接：https://example.com/a"))
        // id 稳定：同一条再算一次结果不变，重复保存不会多出一篇。
        assertEquals(feed, SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_FEED_SAVED }))

        val fragment = SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_NOTE_FRAGMENT })!!
        assertEquals("sync-note-note_fragment-frac-1", fragment.id)
        assertEquals("碎片 · 例子站", fragment.title)
        assertTrue(fragment.bodyMd.contains("意图：参考"))

        val artifact = SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_ARTIFACT })!!
        assertEquals("周会纪要", artifact.title)
        assertTrue(artifact.bodyMd.contains("## 结论"))

        val transcript = SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_TRANSCRIPT })!!
        assertEquals("转写 · note-1", transcript.title)
        assertTrue(transcript.bodyMd.contains("[01:01] 第一段"))
        assertTrue(transcript.bodyMd.contains("[02:05] 第二段"))

        // 题目走练习，不保存为笔记；未知类型也不给。
        assertEquals(null, SyncExtrasStore.toNoteDraft(items.first { it.kind == SyncExtrasStore.KIND_QUESTION }))
        assertEquals(null, SyncExtrasStore.toNoteDraft(items.first().copy(kind = "mystery")))
        // payload 坏了也能保底给出标题，但空内容不算草稿。
        assertEquals(null, SyncExtrasStore.toNoteDraft(items.first().copy(rawJson = "{broken")))
    }

    @Test
    fun attemptItemsParseIntoLocalAttempts() {
        val store = SyncExtrasStore(tempDir())
        store.upsert(
            SyncExtrasStore.KIND_ATTEMPT,
            "android-device-a-q-1-1234",
            "{\"id\":\"android-device-a-q-1-1234\",\"questionId\":\"android-device-a-q-1\",\"mode\":\"drill\"," +
                "\"startedAt\":1234,\"durationMs\":0,\"responseJson\":\"{\\\"bool\\\":true}\",\"correct\":true,\"createdAt\":1234}",
            revision = 1,
            updatedAt = 1234,
        ).getOrThrow()
        val item = store.load().getOrThrow().single()
        assertTrue(SyncExtrasStore.isSupported(SyncExtrasStore.KIND_ATTEMPT))
        assertEquals("作答记录", SyncExtrasStore.kindLabel(SyncExtrasStore.KIND_ATTEMPT))
        assertEquals("作答 · android-device-a-q-1", item.title)
        assertEquals("答对", item.summary)
        assertTrue(SyncExtrasStore.detailText(item.kind, item.rawJson).contains("结果：答对"))

        val attempt = SyncExtrasStore.toPracticeAttempt(item)!!
        assertEquals("android-device-a-q-1", attempt.questionId)
        assertEquals(1234L, attempt.answeredAt)
        assertTrue(attempt.correct)
        assertEquals("{\"bool\":true}", attempt.responseJson)

        // 非作答、缺题目标识、无效时间都不给。
        assertEquals(null, SyncExtrasStore.toPracticeAttempt(item.copy(kind = SyncExtrasStore.KIND_QUESTION)))
        assertEquals(null, SyncExtrasStore.toPracticeAttempt(item.copy(rawJson = "{\"id\":\"a\"}")))
        assertEquals(
            null,
            SyncExtrasStore.toPracticeAttempt(item.copy(rawJson = "{\"questionId\":\"q\",\"createdAt\":0}")),
        )
    }

    @Test
    fun olderRevisionDoesNotOverwriteNewerOne() {
        val dir = tempDir()
        val store = SyncExtrasStore(dir)
        store.upsert(SyncExtrasStore.KIND_ARTIFACT, "a-1", "{\"title\":\"新标题\",\"artifactType\":\"meeting_minutes\"}", 5, 100).getOrThrow()
        val afterOld = store.upsert(SyncExtrasStore.KIND_ARTIFACT, "a-1", "{\"title\":\"旧标题\"}", 4, 200).getOrThrow()
        assertEquals(1, afterOld.size)
        assertEquals("新标题", afterOld.single().title)
        assertEquals(5L, afterOld.single().revision)
        // 同修订更新允许覆盖（同内容地址重放）。
        val afterSame = store.upsert(SyncExtrasStore.KIND_ARTIFACT, "a-1", "{\"title\":\"同修订覆盖\"}", 5, 300).getOrThrow()
        assertEquals("同修订覆盖", afterSame.single().title)
    }

    @Test
    fun corruptFileFailsInsteadOfLookingEmptyAndKindsAreLabelled() {
        val dir = tempDir()
        File(dir, SyncExtrasStore.FILE_NAME).writeText("{broken")
        val result = SyncExtrasStore(dir).load()
        assertTrue(result.isFailure)
        assertEquals(SyncExtrasStore.CORRUPT_MESSAGE, result.exceptionOrNull()?.message)
        assertEquals("题目", SyncExtrasStore.kindLabel(SyncExtrasStore.KIND_QUESTION))
        assertEquals("信息流收藏", SyncExtrasStore.kindLabel(SyncExtrasStore.KIND_FEED_SAVED))
        assertTrue(SyncExtrasStore.isSupported(SyncExtrasStore.KIND_TRANSCRIPT))
        assertTrue(!SyncExtrasStore.isSupported("mystery"))
    }

    @Test
    fun detailTextExpandsSupportedEntities() {
        val question = SyncExtrasStore.detailText(
            SyncExtrasStore.KIND_QUESTION,
            "{\"stem\":\"单选题\",\"options\":[{\"key\":\"A\",\"text\":\"甲\"},{\"key\":\"B\",\"text\":\"乙\"}],\"answer\":{\"keys\":[\"B\"]},\"explanation\":\"因为乙\"}",
        )
        assertTrue(question.contains("A. 甲") && question.contains("B. 乙"))
        assertTrue(question.contains("答案：B") && question.contains("解析：因为乙"))
        val feed = SyncExtrasStore.detailText(
            SyncExtrasStore.KIND_FEED_SAVED,
            "{\"summary\":\"摘要\",\"sourceTitle\":\"来源\",\"author\":\"作者\",\"url\":\"https://example.com/a\"}",
        )
        assertTrue(feed.contains("摘要") && feed.contains("来源：来源 · 作者") && feed.contains("链接：https://example.com/a"))
        val transcript = SyncExtrasStore.detailText(
            SyncExtrasStore.KIND_TRANSCRIPT,
            "{\"noteId\":\"n1\",\"runs\":[{\"sourceRef\":\"a\",\"rev\":1}],\"segments\":[{\"startMs\":65000,\"text\":\"会议内容\"}]}",
        )
        assertTrue(transcript.contains("1 个版本 · 1 段") && transcript.contains("[01:05] 会议内容"))
        assertTrue(SyncExtrasStore.detailText(SyncExtrasStore.KIND_QUESTION, "{broken").contains("无法解析"))
    }

    @Test
    fun toPracticeQuestionParsesQuestionPayloadAndRejectsOthers() {
        val item = SyncExtrasStore.Item(
            kind = SyncExtrasStore.KIND_QUESTION,
            id = "q-1",
            revision = 1,
            title = "题目",
            summary = "",
            updatedAt = 1,
            rawJson = "{\"id\":\"q-1\",\"type\":\"single\",\"stem\":\"单选题\",\"options\":[{\"key\":\"A\",\"text\":\"甲\"},{\"key\":\"B\",\"text\":\"乙\"}],\"answer\":{\"keys\":[\"B\"]}}",
        )
        val question = SyncExtrasStore.toPracticeQuestion(item)
        assertTrue(question != null)
        assertEquals("单选题", question!!.stem)
        assertEquals(listOf("A. 甲", "B. 乙"), question.options)
        assertTrue(QuestionGrader.grade(question, "b").correct)
        assertTrue(SyncExtrasStore.toPracticeQuestion(item.copy(kind = SyncExtrasStore.KIND_FEED_SAVED)) == null)
        assertTrue(SyncExtrasStore.toPracticeQuestion(item.copy(rawJson = "{}")) == null)
    }

    @Test
    fun toOpenUrlOnlyAllowsHttpLinksOnFeedAndFragmentItems() {
        val feed = SyncExtrasStore.Item(
            kind = SyncExtrasStore.KIND_FEED_SAVED, id = "f-1", revision = 1, title = "收藏", summary = "",
            updatedAt = 1, rawJson = "{\"url\":\"https://example.com/news\"}",
        )
        assertEquals("https://example.com/news", SyncExtrasStore.toOpenUrl(feed))
        val fragment = feed.copy(kind = SyncExtrasStore.KIND_NOTE_FRAGMENT, rawJson = "{\"sourceUrl\":\"http://example.com/a\"}")
        assertEquals("http://example.com/a", SyncExtrasStore.toOpenUrl(fragment))
        assertTrue(SyncExtrasStore.toOpenUrl(feed.copy(rawJson = "{\"url\":\"javascript:alert(1)\"}")) == null)
        assertTrue(SyncExtrasStore.toOpenUrl(feed.copy(rawJson = "{\"url\":\"file:///etc/passwd\"}")) == null)
        assertTrue(SyncExtrasStore.toOpenUrl(feed.copy(rawJson = "{}")) == null)
        assertTrue(SyncExtrasStore.toOpenUrl(feed.copy(kind = SyncExtrasStore.KIND_QUESTION)) == null)
    }
}
