package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import java.io.File

/**
 * Android 本地存储 SQLite 化的第一步：同步扩展实体只读缓存改用 SQLite。
 *
 * 表 `sync_extras(kind,id,revision,title,summary,updated_at,raw_json)`，主键 (kind,id)；
 * 首次创建且表为空时从旧的 `store/sync-extras.json` 自动导入（导入失败不删旧文件）。
 * 高修订覆盖低修订、展示标题/摘要解析与 JSON 版共用 `SyncExtrasStore.describe`。
 */
class SqliteSyncExtrasStore(
    context: Context,
    private val legacyDir: File,
) : SyncExtrasSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS sync_extras (
                    kind TEXT NOT NULL,
                    id TEXT NOT NULL,
                    revision INTEGER NOT NULL,
                    title TEXT NOT NULL,
                    summary TEXT NOT NULL,
                    updated_at INTEGER NOT NULL,
                    raw_json TEXT NOT NULL,
                    PRIMARY KEY (kind, id)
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
            val count = db.rawQuery("SELECT COUNT(*) FROM sync_extras", null).use { cursor ->
                if (cursor.moveToFirst()) cursor.getInt(0) else 0
            }
            if (count > 0) return
            val legacy = SyncExtrasStore(legacyDir).load().getOrNull() ?: return
            if (legacy.isEmpty()) return
            db.beginTransaction()
            try {
                for (item in legacy) {
                    val values = ContentValues().apply {
                        put("kind", item.kind)
                        put("id", item.id)
                        put("revision", item.revision)
                        put("title", item.title)
                        put("summary", item.summary)
                        put("updated_at", item.updatedAt)
                        put("raw_json", item.rawJson)
                    }
                    db.insertWithOnConflict("sync_extras", null, values, SQLiteDatabase.CONFLICT_IGNORE)
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在，后续同步会重新写入。
        }
    }

    @Synchronized
    override fun load(): Result<List<SyncExtrasStore.Item>> {
        return try {
            val db = helper.readableDatabase
            val items = ArrayList<SyncExtrasStore.Item>()
            db.rawQuery(
                "SELECT kind, id, revision, title, summary, updated_at, raw_json FROM sync_extras ORDER BY updated_at DESC, kind ASC, id ASC",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) {
                    items.add(
                        SyncExtrasStore.Item(
                            kind = cursor.getString(0),
                            id = cursor.getString(1),
                            revision = cursor.getLong(2),
                            title = cursor.getString(3),
                            summary = cursor.getString(4),
                            updatedAt = cursor.getLong(5),
                            rawJson = cursor.getString(6),
                        ),
                    )
                }
            }
            Result.success(items)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步扩展内容 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun upsert(
        kind: String,
        id: String,
        rawJson: String,
        revision: Long,
        updatedAt: Long,
    ): Result<List<SyncExtrasStore.Item>> {
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                var existingRevision = Long.MIN_VALUE
                db.rawQuery("SELECT revision FROM sync_extras WHERE kind = ? AND id = ?", arrayOf(kind, id)).use { cursor ->
                    if (cursor.moveToFirst()) existingRevision = cursor.getLong(0)
                }
                if (existingRevision <= revision) {
                    val display = SyncExtrasStore.describe(kind, rawJson)
                    val values = ContentValues().apply {
                        put("kind", kind)
                        put("id", id)
                        put("revision", revision)
                        put("title", display.first)
                        put("summary", display.second)
                        put("updated_at", updatedAt)
                        put("raw_json", rawJson)
                    }
                    db.insertWithOnConflict("sync_extras", null, values, SQLiteDatabase.CONFLICT_REPLACE)
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            load()
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步扩展内容 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    companion object {
        const val DB_NAME = "sync_extras.db"
        const val DB_VERSION = 1
    }
}
