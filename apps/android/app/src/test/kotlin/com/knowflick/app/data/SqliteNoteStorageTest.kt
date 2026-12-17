package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import com.knowflick.app.domain.NoteView
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqliteNoteStorageTest {

    @Test
    fun migratesLegacyJsonAndKeepsEditDeleteAndSnapshotSemantics() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteNoteBackend.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-notes-${System.nanoTime()}").apply { mkdirs() }
            val legacy = NoteStorage(legacyDir)
            val imported = legacy.importNotes(
                listOf(NoteView(id = "n1", title = "旧标题", bodyMd = "旧正文", currentRevision = 1, createdAt = 10, updatedAt = 10)),
                now = 10,
            )
            assertEquals(1, imported.added)

            val storeDir = File(context.cacheDir, "sqlite-notes-${System.nanoTime()}").apply { mkdirs() }
            val storage = NoteStorage(storeDir, SqliteNoteBackend(context, legacyDir))
            val initial = storage.snapshot()
            assertNull(initial.error)
            assertEquals("旧标题", initial.notes.single().title)
            assertEquals(1, initial.revisions.size)

            // 编辑追加修订，当前态与历史一起更新。
            val saved = storage.applyEdit("n1", baseRevision = 1, title = "新标题", bodyMd = "新正文", now = 20)
            assertTrue(saved is com.knowflick.app.domain.NoteSaveOutcome.Saved)
            val afterEdit = storage.snapshot()
            assertEquals(2L, afterEdit.notes.single().currentRevision)
            assertEquals("新标题", afterEdit.notes.single().title)
            assertEquals(2, afterEdit.revisions.size)

            // 同步回退点：写入 → 改坏 → 恢复。
            val snapshotPath = storage.writeSyncSnapshot(30)
            assertNotNull(snapshotPath)
            assertTrue(storage.listSyncSnapshots().isNotEmpty())
            storage.applyEdit("n1", baseRevision = 2, title = "回退前标题", bodyMd = "回退前正文", now = 40)
            assertEquals("回退前标题", storage.snapshot().notes.single().title)
            val restoreError = storage.restoreSyncSnapshot(storage.listSyncSnapshots().first())
            assertNull(restoreError)
            assertEquals("新标题", storage.snapshot().notes.single().title)

            // 删除/恢复只改删除态、不追加修订。
            assertNull(storage.deleteNote("n1", now = 50))
            assertTrue(storage.snapshot().notes.single().isDeleted)
            assertNull(storage.restoreNote("n1", now = 60))
            assertTrue(!storage.snapshot().notes.single().isDeleted)
            assertEquals(2, storage.snapshot().revisions.size)
        } finally {
            context.deleteDatabase(SqliteNoteBackend.DB_NAME)
        }
    }
}
