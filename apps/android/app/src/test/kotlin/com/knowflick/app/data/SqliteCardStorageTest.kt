package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import com.knowflick.app.domain.CardSource
import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.domain.Tombstone
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class SqliteCardStorageTest {

    private fun card(id: String, headline: String) =
        KnowledgeCard.create("学习", headline, "摘要", "正文", source = CardSource.IMPORTED).copy(id = id)

    @Test
    fun migratesLegacyJsonAndSupportsCardsSettingsTombstonesAndHistory() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteCardBackend.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-cards-${System.nanoTime()}").apply { mkdirs() }
            val legacy = CardStorage(legacyDir)
            assertTrue(legacy.saveCards(listOf(card("c1", "旧卡片"))) is CardSaveResult.Saved)
            assertTrue(legacy.saveSettingsJson("{\"model\":\"deepseek-chat\"}"))
            assertTrue(legacy.saveSpeechJson("{\"rate\":1.2}"))
            assertTrue(legacy.saveTombstones(listOf(Tombstone("c-old", 100))))
            assertTrue(legacy.saveSearchHistory(listOf("复习", "SQLite")))

            val storeDir = File(context.cacheDir, "sqlite-cards-${System.nanoTime()}").apply { mkdirs() }
            val storage = CardStorage(storeDir, SqliteCardBackend(context, legacyDir))
            assertEquals("旧卡片", storage.loadCards().single().headline)
            assertEquals("{\"model\":\"deepseek-chat\"}", storage.loadSettingsJson())
            assertEquals("{\"rate\":1.2}", storage.loadSpeechJson())
            assertEquals(listOf(Tombstone("c-old", 100)), storage.loadTombstones())
            assertEquals(listOf("复习", "SQLite"), storage.loadSearchHistory())

            val result = storage.updateCards { cards -> cards + card("c2", "新卡片") }
            assertTrue(result is CardSaveResult.Saved)
            assertEquals(listOf("旧卡片", "新卡片"), storage.loadCards().map { it.headline })
            assertTrue(storage.saveTombstones(listOf(Tombstone("c-x", 200))))
            assertEquals("c-x", storage.loadTombstones().single().id)
            assertTrue(storage.saveSearchHistory(listOf("新搜索")))
            assertEquals(listOf("新搜索"), storage.loadSearchHistory())

            val reopened = CardStorage(storeDir, SqliteCardBackend(context, File(context.cacheDir, "empty-legacy")))
            assertEquals(2, reopened.loadCards().size)
            assertEquals("{\"model\":\"deepseek-chat\"}", reopened.loadSettingsJson())
            assertEquals("c-x", reopened.loadTombstones().single().id)
        } finally {
            context.deleteDatabase(SqliteCardBackend.DB_NAME)
        }
    }
}
