package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import java.io.File

/**
 * Android 本地存储 SQLite 化：离线待回传队列（note_id 集合）。
 *
 * 表 `note_outbox`；首次启动为空时从旧的 `store/note-offline-outbox.json` 自动导入。
 * 写失败返回 false（调用方据此让保存路径报错），不静默吞掉。
 */
class SqliteNoteOfflineOutbox(
    context: Context,
    private val legacyDir: File,
) : NoteOutboxSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS note_outbox (
                    note_id TEXT PRIMARY KEY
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
            val count = db.rawQuery("SELECT COUNT(*) FROM note_outbox", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            if (count > 0) return
            val legacy = NoteOfflineOutbox(legacyDir).pendingIds().getOrNull() ?: return
            if (legacy.isEmpty()) return
            db.beginTransaction()
            try {
                for (id in legacy) {
                    db.insertWithOnConflict(
                        "note_outbox", null,
                        ContentValues().apply { put("note_id", id) },
                        SQLiteDatabase.CONFLICT_IGNORE,
                    )
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在。
        }
    }

    @Synchronized
    override fun pendingIds(): Result<List<String>> {
        return try {
            val ids = ArrayList<String>()
            helper.readableDatabase.rawQuery("SELECT note_id FROM note_outbox ORDER BY note_id", null).use { cursor ->
                while (cursor.moveToNext()) ids.add(cursor.getString(0))
            }
            Result.success(ids)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("待回传队列 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun countOrError(): Int = pendingIds().fold(onSuccess = { it.size }, onFailure = { -1 })

    @Synchronized
    override fun markDirty(noteId: String): Boolean {
        if (noteId.isBlank()) return true
        return try {
            helper.writableDatabase.insertWithOnConflict(
                "note_outbox", null,
                ContentValues().apply { put("note_id", noteId) },
                SQLiteDatabase.CONFLICT_IGNORE,
            )
            true
        } catch (_: Exception) {
            false
        }
    }

    @Synchronized
    override fun clear(): Boolean {
        return try {
            helper.writableDatabase.delete("note_outbox", null, null)
            true
        } catch (_: Exception) {
            false
        }
    }

    companion object {
        const val DB_NAME = "note_outbox.db"
        const val DB_VERSION = 1
    }
}
