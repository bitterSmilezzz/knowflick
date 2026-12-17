package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqliteSyncConfigStoreTest {

    @Test
    fun migratesLegacyJsonAndSavesConfig() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteSyncConfigStore.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-config-${System.nanoTime()}").apply { mkdirs() }
            SyncConfigStore(legacyDir).save(
                SyncConfigStore.Config(baseUrl = "https://dav.example.com", username = "alice", deviceId = "device-a"),
            ).getOrThrow()

            val store = SqliteSyncConfigStore(context, legacyDir)
            val migrated = store.load().getOrThrow()
            assertEquals("https://dav.example.com", migrated.baseUrl)
            assertEquals("alice", migrated.username)
            assertEquals("device-a", migrated.deviceId)
            assertTrue(migrated.isConfigured)

            store.save(SyncConfigStore.Config(baseUrl = "https://dav2.example.com", username = "bob", deviceId = "device-b")).getOrThrow()
            val reopened = SqliteSyncConfigStore(context, File(context.cacheDir, "empty-legacy")).load().getOrThrow()
            assertEquals("https://dav2.example.com", reopened.baseUrl)
            assertEquals("bob", reopened.username)
            assertEquals("device-b", reopened.deviceId)
            assertFalse(SyncConfigStore(File(context.cacheDir, "none")).load().getOrThrow().isConfigured)
        } finally {
            context.deleteDatabase(SqliteSyncConfigStore.DB_NAME)
        }
    }
}
