package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.knowflick.app.domain.CardJson
import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.domain.Tombstone
import java.io.File
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json

/**
 * Android 本地存储 SQLite 化：卡库（卡片 + 设置/语音/墓碑/搜索历史）。
 *
 * 表 `cards_local(id, seq, card_json)` 与 `card_kv(key, value)`；整库写入在事务里替换，
 * 首次启动表为空时从旧 `cards.json`/`settings.json`/`speech.json`/`tombstones.json`/
 * `search_history.json` 自动迁移（迁移失败不删旧文件）。
 */
class SqliteCardBackend(
    context: Context,
    private val legacyDir: File,
) : CardStorageBackend {

    private val json = Json { ignoreUnknownKeys = true }

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS cards_local (
                    id TEXT PRIMARY KEY,
                    seq INTEGER NOT NULL,
                    card_json TEXT NOT NULL
                )""",
            )
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS card_kv (
                    key TEXT PRIMARY KEY,
                    value TEXT NOT NULL
                )""",
            )
        }

        override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit
    }

    init {
        migrateLegacyJsonIfNeeded()
    }

    private fun getKv(db: SQLiteDatabase, key: String): String? {
        db.rawQuery("SELECT value FROM card_kv WHERE key = ? LIMIT 1", arrayOf(key)).use { cursor ->
            return if (cursor.moveToFirst()) cursor.getString(0) else null
        }
    }

    private fun putKv(db: SQLiteDatabase, key: String, value: String) {
        db.insertWithOnConflict(
            "card_kv", null,
            ContentValues().apply {
                put("key", key)
                put("value", value)
            },
            SQLiteDatabase.CONFLICT_REPLACE,
        )
    }

    private fun migrateLegacyJsonIfNeeded() {
        try {
            val db = helper.writableDatabase
            val cardsCount = db.rawQuery("SELECT COUNT(*) FROM cards_local", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            val legacy = CardStorage(legacyDir)
            if (cardsCount == 0) {
                val cards = legacy.loadCards()
                if (cards.isNotEmpty()) insertCards(db, cards)
            }
            if (getKv(db, KEY_SETTINGS) == null) legacy.loadSettingsJson()?.let { putKv(db, KEY_SETTINGS, it) }
            if (getKv(db, KEY_SPEECH) == null) legacy.loadSpeechJson()?.let { putKv(db, KEY_SPEECH, it) }
            if (getKv(db, KEY_TOMBSTONES) == null) {
                val tombstones = legacy.loadTombstones()
                if (tombstones.isNotEmpty()) putKv(db, KEY_TOMBSTONES, encodeTombstones(tombstones))
            }
            if (getKv(db, KEY_SEARCH_HISTORY) == null) {
                val history = legacy.loadSearchHistory()
                if (history.isNotEmpty()) putKv(db, KEY_SEARCH_HISTORY, encodeStrings(history))
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧文件仍在。
        }
    }

    private fun insertCards(db: SQLiteDatabase, cards: List<KnowledgeCard>): Boolean {
        db.beginTransaction()
        return try {
            db.delete("cards_local", null, null)
            for ((index, card) in cards.withIndex()) {
                val values = ContentValues().apply {
                    put("id", card.id)
                    put("seq", index)
                    put("card_json", CardJson.toJsonElement(card).toString())
                }
                db.insertOrThrow("cards_local", null, values)
            }
            db.setTransactionSuccessful()
            true
        } catch (_: Exception) {
            false
        } finally {
            db.endTransaction()
        }
    }

    private fun encodeTombstones(tombstones: List<Tombstone>): String =
        json.encodeToString(ListSerializer(Tombstone.serializer()), tombstones)

    private fun encodeStrings(values: List<String>): String =
        json.encodeToString(ListSerializer(String.serializer()), values)

    @Synchronized
    override fun loadCards(): List<KnowledgeCard> {
        return try {
            val cards = ArrayList<KnowledgeCard>()
            helper.readableDatabase.rawQuery("SELECT card_json FROM cards_local ORDER BY seq", null).use { cursor ->
                while (cursor.moveToNext()) {
                    runCatching { CardJson.fromJsonElement(json.parseToJsonElement(cursor.getString(0))) }
                        .getOrNull()?.let { cards.add(it) }
                }
            }
            cards
        } catch (_: Exception) {
            emptyList()
        }
    }

    @Synchronized
    override fun saveCards(cards: List<KnowledgeCard>): CardSaveResult {
        return try {
            if (insertCards(helper.writableDatabase, cards)) {
                CardSaveResult.Saved
            } else {
                CardSaveResult.Failed("卡库 SQLite 写入失败：事务提交失败")
            }
        } catch (error: Exception) {
            CardSaveResult.Failed("卡库 SQLite 写入失败：${error.message ?: "未知错误"}")
        }
    }

    @Synchronized
    override fun loadSettingsJson(): String? = try {
        getKv(helper.readableDatabase, KEY_SETTINGS)
    } catch (_: Exception) {
        null
    }

    @Synchronized
    override fun saveSettingsJson(json: String): Boolean = try {
        putKv(helper.writableDatabase, KEY_SETTINGS, json)
        true
    } catch (_: Exception) {
        false
    }

    @Synchronized
    override fun loadSpeechJson(): String? = try {
        getKv(helper.readableDatabase, KEY_SPEECH)
    } catch (_: Exception) {
        null
    }

    @Synchronized
    override fun saveSpeechJson(json: String): Boolean = try {
        putKv(helper.writableDatabase, KEY_SPEECH, json)
        true
    } catch (_: Exception) {
        false
    }

    @Synchronized
    override fun loadTombstones(): List<Tombstone> {
        return try {
            val raw = getKv(helper.readableDatabase, KEY_TOMBSTONES) ?: return emptyList()
            json.decodeFromString(ListSerializer(Tombstone.serializer()), raw)
        } catch (_: Exception) {
            emptyList()
        }
    }

    @Synchronized
    override fun saveTombstones(tombstones: List<Tombstone>): Boolean {
        val capped = if (tombstones.size <= CardStorage.TOMBSTONE_CAP) tombstones else {
            tombstones.sortedBy { it.deletedAt }.takeLast(CardStorage.TOMBSTONE_CAP)
        }
        return try {
            putKv(helper.writableDatabase, KEY_TOMBSTONES, encodeTombstones(capped))
            true
        } catch (_: Exception) {
            false
        }
    }

    @Synchronized
    override fun loadSearchHistory(): List<String> {
        return try {
            val raw = getKv(helper.readableDatabase, KEY_SEARCH_HISTORY) ?: return emptyList()
            json.decodeFromString(ListSerializer(String.serializer()), raw)
        } catch (_: Exception) {
            emptyList()
        }
    }

    @Synchronized
    override fun saveSearchHistory(history: List<String>): Boolean = try {
        putKv(helper.writableDatabase, KEY_SEARCH_HISTORY, encodeStrings(history))
        true
    } catch (_: Exception) {
        false
    }

    companion object {
        const val DB_NAME = "cards.db"
        const val DB_VERSION = 1
        private const val KEY_SETTINGS = "settings_json"
        private const val KEY_SPEECH = "speech_json"
        private const val KEY_TOMBSTONES = "tombstones"
        private const val KEY_SEARCH_HISTORY = "search_history"
    }
}
