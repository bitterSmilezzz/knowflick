package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqliteSyncStateStoreTest {

    @Test
    fun migratesLegacyJsonAndMirrorsJsonSemantics() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteSyncStateStore.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-sync-state-${System.nanoTime()}").apply { mkdirs() }
            val legacy = SyncStateStore(legacyDir)
            assertEquals(1L, legacy.touch("note", "legacy-note").getOrThrow())
            legacy.rememberShard("note-legacy-r1.abc").getOrThrow()

            val store = SqliteSyncStateStore(context, legacyDir)
            val migrated = store.load().getOrThrow()
            assertEquals(1L, migrated.entities.getValue(SyncStateStore.keyOf("note", "legacy-note")).revision)
            assertTrue(migrated.entities.getValue(SyncStateStore.keyOf("note", "legacy-note")).localDirty)
            assertTrue(migrated.seenShards.contains("note-legacy-r1.abc"))

            // touch 递增版本并置脏；墓碑按 TombstoneUpdate 解析。
            assertEquals(2L, store.touch("note", "legacy-note").getOrThrow())
            val deletedAt = store.touch(
                "note", "legacy-note",
                SyncStateStore.TombstoneUpdate.SET(1234L),
            ).getOrThrow()
            assertEquals(3L, deletedAt)
            assertEquals(1234L, store.load().getOrThrow().entities.getValue("note/legacy-note").deletedAt)

            // KEEP 保持墓碑，CLEAR 清空墓碑。
            store.touch("note", "legacy-note", SyncStateStore.TombstoneUpdate.KEEP).getOrThrow()
            assertEquals(1234L, store.load().getOrThrow().entities.getValue("note/legacy-note").deletedAt)
            store.touch("note", "legacy-note", SyncStateStore.TombstoneUpdate.CLEAR).getOrThrow()
            assertNull(store.load().getOrThrow().entities.getValue("note/legacy-note").deletedAt)

            // acknowledge 写基线、清脏、版本只增不减。
            val acked = store.acknowledge("note", "legacy-note", syncedRevision = 5, baseFingerprint = "fp-1").getOrThrow()
            assertEquals(5L, acked.revision)
            assertEquals(5L, acked.syncedRevision)
            assertFalse(acked.localDirty)
            assertEquals("fp-1", acked.baseFingerprint)
            val ackOld = store.acknowledge("note", "legacy-note", syncedRevision = 4, baseFingerprint = "fp-old").getOrThrow()
            assertEquals(5L, ackOld.revision)
            assertEquals(4L, ackOld.syncedRevision)
            // 远端先到、本端从未写过也落一行。
            val first = store.acknowledge("note", "remote-only", syncedRevision = 2, baseFingerprint = "fp-2").getOrThrow()
            assertEquals(2L, first.revision)
            assertFalse(first.localDirty)

            // 分片回执去重。
            store.rememberShard("shard-1").getOrThrow()
            store.rememberShard("shard-1").getOrThrow()
            store.rememberShard("  ").getOrThrow()
            assertTrue(store.hasSeenShard("shard-1").getOrThrow())
            assertFalse(store.hasSeenShard("shard-2").getOrThrow())

            // 新实例共享同一 SQLite 文件。
            val reopened = SqliteSyncStateStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow()
            assertEquals(2, reopened.entities.size)
            assertEquals(5L, reopened.entities.getValue("note/legacy-note").revision)
            assertTrue(reopened.seenShards.contains("shard-1"))
        } finally {
            context.deleteDatabase(SqliteSyncStateStore.DB_NAME)
        }
    }
}
