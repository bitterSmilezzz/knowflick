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
class SqliteSyncConflictStoreTest {

    private fun conflict(id: String, remoteTitle: String, detectedAt: Long) = SyncConflictStore.Conflict(
        kind = "note",
        id = id,
        localJson = "{\"id\":\"$id\"}",
        remoteJson = "{\"id\":\"$id\",\"title\":\"$remoteTitle\"}",
        localRevision = 1,
        remoteRevision = 2,
        detectedAt = detectedAt,
        localTitle = "本地",
        localPreview = "本地预览",
        remoteTitle = remoteTitle,
        remoteBody = "远端正文",
        remotePreview = "远端预览",
    )

    @Test
    fun migratesLegacyJsonRecordsAndResolvesConflicts() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteSyncConflictStore.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-conflicts-${System.nanoTime()}").apply { mkdirs() }
            val legacy = SyncConflictStore(legacyDir)
            legacy.record(conflict("n1", "旧远端标题", 100)).getOrThrow()

            val store = SqliteSyncConflictStore(context, legacyDir)
            val migrated = store.load().getOrThrow()
            assertEquals(1, migrated.size)
            assertEquals("旧远端标题", migrated.single().remoteTitle)
            assertEquals("远端正文", migrated.single().remoteBody)

            // 同一实体再记冲突只留最新一条。
            store.record(conflict("n1", "新远端标题", 200)).getOrThrow()
            store.record(conflict("n2", "第二条", 300)).getOrThrow()
            val after = store.load().getOrThrow()
            assertEquals(2, after.size)
            assertEquals("新远端标题", after.first { it.id == "n1" }.remoteTitle)

            store.resolve("note", "n1").getOrThrow()
            val afterResolve = store.load().getOrThrow()
            assertEquals(listOf("n2"), afterResolve.map { it.id })
            // 不存在的解决是幂等成功。
            store.resolve("note", "missing").getOrThrow()
            assertTrue(SqliteSyncConflictStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow().any { it.id == "n2" })
        } finally {
            context.deleteDatabase(SqliteSyncConflictStore.DB_NAME)
        }
    }
}
