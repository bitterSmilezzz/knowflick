package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqliteSyncExtrasStoreTest {

    @Test
    fun migratesLegacyJsonAndKeepsNewestRevision() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteSyncExtrasStore.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-extras-${System.nanoTime()}").apply { mkdirs() }
            val legacy = SyncExtrasStore(legacyDir)
            legacy.upsert(
                SyncExtrasStore.KIND_QUESTION,
                "q-1",
                "{\"id\":\"q-1\",\"type\":\"judge\",\"stem\":\"旧题干\"}",
                revision = 2,
                updatedAt = 100,
            ).getOrThrow()

            val store = SqliteSyncExtrasStore(context, legacyDir)
            val migrated = store.load().getOrThrow()
            assertEquals(1, migrated.size)
            assertEquals("旧题干", migrated.single().title)
            assertEquals(2L, migrated.single().revision)

            store.upsert(
                SyncExtrasStore.KIND_FEED_SAVED,
                "f-1",
                "{\"id\":\"f-1\",\"title\":\"新收藏\",\"summary\":\"摘要\"}",
                revision = 1,
                updatedAt = 200,
            ).getOrThrow()
            // 低修订不覆盖高修订。
            val afterOld = store.upsert(
                SyncExtrasStore.KIND_QUESTION,
                "q-1",
                "{\"id\":\"q-1\",\"stem\":\"不应覆盖\"}",
                revision = 1,
                updatedAt = 300,
            ).getOrThrow()
            assertEquals("旧题干", afterOld.first { it.id == "q-1" }.title)
            val afterNew = store.upsert(
                SyncExtrasStore.KIND_QUESTION,
                "q-1",
                "{\"id\":\"q-1\",\"type\":\"judge\",\"stem\":\"新题干\"}",
                revision = 3,
                updatedAt = 400,
            ).getOrThrow()
            assertEquals("新题干", afterNew.first { it.id == "q-1" }.title)
            assertEquals(2, afterNew.size)
            // 新实例共享同一 SQLite 文件。
            val reopened = SqliteSyncExtrasStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow()
            assertEquals(2, reopened.size)
            assertTrue(reopened.any { it.id == "f-1" && it.title == "新收藏" })
        } finally {
            context.deleteDatabase(SqliteSyncExtrasStore.DB_NAME)
        }
    }
}
