package com.knowflick.app.data

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import com.knowflick.app.ai.CardChatMessage
import com.knowflick.app.ai.CardChatSession
import com.knowflick.app.ai.MessageSender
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
class SqliteChatSessionStorageTest {

    private fun session(cardId: String, text: String) = CardChatSession(
        cardId = cardId,
        cardHeadline = "卡片标题",
        messages = listOf(CardChatMessage(sender = MessageSender.USER, content = text)),
    )

    @Test
    fun migratesLegacyJsonSavesLoadsAndClearsSessions() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.deleteDatabase(SqliteChatSessionStorage.DB_NAME)
        try {
            val legacyDir = File(context.cacheDir, "legacy-chat-${System.nanoTime()}").apply { mkdirs() }
            val legacy = ChatSessionStorage(legacyDir)
            assertTrue(legacy.saveSession(session("card-legacy", "旧会话")))

            val storage = SqliteChatSessionStorage(context, legacyDir)
            val migrated = storage.loadSession("card-legacy")
            assertNotNull(migrated)
            assertEquals("旧会话", migrated.messages.single().content)
            assertNotNull(storage.getCachedSession("card-legacy"))

            assertTrue(storage.saveSession(session("card-new", "新会话")))
            assertEquals("新会话", storage.loadSession("card-new")?.messages?.single()?.content)
            // 空消息会话不落盘。
            assertTrue(storage.saveSession(CardChatSession(cardId = "card-empty", cardHeadline = "空", messages = emptyList())))
            assertNull(storage.loadSession("card-empty"))

            assertTrue(storage.clearSession("card-new"))
            assertNull(storage.loadSession("card-new"))
            assertNull(storage.getCachedSession("card-new"))

            val reopened = SqliteChatSessionStorage(context, File(context.cacheDir, "empty-legacy"))
            assertNotNull(reopened.loadSession("card-legacy"))
            assertNull(reopened.loadSession("card-new"))
        } finally {
            context.deleteDatabase(SqliteChatSessionStorage.DB_NAME)
        }
    }
}
