package com.knowflick.app

import android.app.Application
import androidx.test.core.app.ApplicationProvider
import com.knowflick.app.data.SyncExtrasStore
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** 同步内容 → 本地笔记：保存后出现在笔记列表、重复保存不新增、题目等类型拒绝。 */
@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class KnowFlickViewModelExtrasNoteTest {

    private val application: Application = ApplicationProvider.getApplicationContext()

    @Test
    fun saveSyncedExtraAsNoteCreatesLocalNoteOnceAndRejectsQuestions(): Unit = runBlocking {
        val storeDir = File(application.filesDir, "store")
        val dbNames = listOf("notes.db", "sync_state.db")
        storeDir.deleteRecursively()
        for (name in dbNames) application.deleteDatabase(name)
        try {
            val vm = KnowFlickViewModel(application)
            val item = SyncExtrasStore.Item(
                kind = SyncExtrasStore.KIND_FEED_SAVED,
                id = "f-100",
                revision = 1,
                title = "收藏的新闻",
                summary = "摘要",
                updatedAt = 100,
                rawJson = "{\"id\":\"f-100\",\"title\":\"收藏的新闻\",\"summary\":\"摘要内容\",\"url\":\"https://example.com/n\"}",
            )
            assertNull(vm.saveSyncedExtraAsNote(item))
            val saved = vm.noteList.firstOrNull { it.id == "sync-note-feedsaved-f-100" }
            assertNotNull(saved, "保存后应出现在本地笔记列表：${vm.noteList.map { it.id }}")
            assertEquals("收藏的新闻", saved.title)
            assertTrue(saved.bodyMd.contains("摘要内容"))

            // 重复保存同一篇：不新增，返回可展示的提示。
            val again = vm.saveSyncedExtraAsNote(item)
            assertNotNull(again)
            assertEquals(1, vm.noteList.count { it.id == "sync-note-feedsaved-f-100" })

            // 题目走练习，不转成笔记。
            val question = item.copy(kind = SyncExtrasStore.KIND_QUESTION, id = "q-1")
            assertNotNull(vm.saveSyncedExtraAsNote(question))
        } finally {
            for (name in dbNames) application.deleteDatabase(name)
            storeDir.deleteRecursively()
        }
    }
}
