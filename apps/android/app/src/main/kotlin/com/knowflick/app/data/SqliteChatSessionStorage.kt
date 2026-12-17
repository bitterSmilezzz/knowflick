package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.knowflick.app.ai.CardChatSession
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json

/**
 * Android 本地存储 SQLite 化：卡片追问会话（chat_sessions 表）。
 *
 * 保留 JSON 版的三条语义：内存缓存命中直接返回；清除立即清缓存并删库（防止迟到读复活）；
 * 空消息会话不落盘。首次启动表为空时从旧 `store/chat_sessions.json` 自动导入。
 */
class SqliteChatSessionStorage(
    context: Context,
    private val legacyDir: File,
) : ChatSessionSink {

    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }
    private val sessionCache = ConcurrentHashMap<String, CardChatSession>()

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS chat_sessions (
                    card_id TEXT PRIMARY KEY,
                    session_json TEXT NOT NULL
                )""",
            )
        }

        override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit
    }

    init {
        migrateLegacyJsonIfNeeded()
    }

    private fun migrateLegacyJsonIfNeeded() {
        try {
            val db = helper.writableDatabase
            val count = db.rawQuery("SELECT COUNT(*) FROM chat_sessions", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            if (count > 0) return
            val legacyFile = File(legacyDir, "chat_sessions.json")
            if (!legacyFile.isFile) return
            val sessions = runCatching {
                json.decodeFromString(ListSerializer(CardChatSession.serializer()), legacyFile.readText())
            }.getOrNull() ?: return
            db.beginTransaction()
            try {
                for (session in sessions) {
                    if (session.messages.isEmpty()) continue
                    insertSession(db, session)
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在。
        }
    }

    private fun insertSession(db: SQLiteDatabase, session: CardChatSession) {
        val encoded = json.encodeToString(CardChatSession.serializer(), session)
        db.insertWithOnConflict(
            "chat_sessions", null,
            ContentValues().apply {
                put("card_id", session.cardId)
                put("session_json", encoded)
            },
            SQLiteDatabase.CONFLICT_REPLACE,
        )
    }

    @Synchronized
    override fun loadSession(cardId: String): CardChatSession? {
        sessionCache[cardId]?.let { return it }
        return try {
            helper.readableDatabase.rawQuery(
                "SELECT session_json FROM chat_sessions WHERE card_id = ? LIMIT 1", arrayOf(cardId),
            ).use { cursor ->
                if (!cursor.moveToFirst()) return null
                val session = runCatching {
                    json.decodeFromString(CardChatSession.serializer(), cursor.getString(0))
                }.getOrNull() ?: return null
                sessionCache[cardId] = session
                session
            }
        } catch (_: Exception) {
            null
        }
    }

    @Synchronized
    override fun saveSession(session: CardChatSession): Boolean {
        if (session.messages.isEmpty()) return true
        sessionCache[session.cardId] = session
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                insertSession(db, session)
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            true
        } catch (_: Exception) {
            false
        }
    }

    @Synchronized
    override fun clearSession(cardId: String): Boolean {
        sessionCache.remove(cardId)
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                db.delete("chat_sessions", "card_id = ?", arrayOf(cardId))
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            true
        } catch (_: Exception) {
            false
        }
    }

    override fun getCachedSession(cardId: String): CardChatSession? = sessionCache[cardId]

    companion object {
        const val DB_NAME = "chat_sessions.db"
        const val DB_VERSION = 1
    }
}
