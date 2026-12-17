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
class SqliteNoteOfflineOutboxTest {

    @Test
    fun migratesLegacyJsonAndMaintainsPendingIds() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteNoteOfflineOutbox.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-outbox-${System.nanoTime()}").apply { mkdirs() }
            NoteOfflineOutbox(legacyDir).markDirty("legacy-note")

            val outbox = SqliteNoteOfflineOutbox(context, legacyDir)
            assertEquals(listOf("legacy-note"), outbox.pendingIds().getOrThrow())
            assertEquals(1, outbox.countOrError())

            assertTrue(outbox.markDirty("n2"))
            assertTrue(outbox.markDirty("n2"))
            assertTrue(outbox.markDirty("  "))
            assertEquals(listOf("legacy-note", "n2"), outbox.pendingIds().getOrThrow())
            assertEquals(2, SqliteNoteOfflineOutbox(context, File(context.cacheDir, "empty-legacy")).countOrError())
            assertTrue(outbox.clear())
            assertEquals(0, outbox.countOrError())
            assertTrue(outbox.pendingIds().getOrThrow().isEmpty())
        } finally {
            context.deleteDatabase(SqliteNoteOfflineOutbox.DB_NAME)
        }
    }
}
