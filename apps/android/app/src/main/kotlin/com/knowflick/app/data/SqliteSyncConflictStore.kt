package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import java.io.File

/**
 * Android 本地存储 SQLite 化第四步：同步冲突副本（未解决冲突的本地/远端内容与展示字段）。
 *
 * 表 `sync_conflicts` 主键 (kind,id)（同一实体只留最新一条）；首次启动为空时从旧的
 * `store/sync-conflicts.json` 自动导入（失败保留旧文件）。
 */
class SqliteSyncConflictStore(
    context: Context,
    private val legacyDir: File,
) : SyncConflictSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS sync_conflicts (
                    kind TEXT NOT NULL,
                    id TEXT NOT NULL,
                    local_json TEXT NOT NULL,
                    remote_json TEXT NOT NULL,
                    local_revision INTEGER NOT NULL,
                    remote_revision INTEGER NOT NULL,
                    detected_at INTEGER NOT NULL,
                    local_title TEXT NOT NULL,
                    local_preview TEXT NOT NULL,
                    remote_title TEXT NOT NULL,
                    remote_body TEXT NOT NULL,
                    remote_preview TEXT NOT NULL,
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
            val count = db.rawQuery("SELECT COUNT(*) FROM sync_conflicts", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            if (count > 0) return
            val legacy = SyncConflictStore(legacyDir).load().getOrNull() ?: return
            if (legacy.isEmpty()) return
            db.beginTransaction()
            try {
                for (conflict in legacy) insertConflict(db, conflict)
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在。
        }
    }

    private fun insertConflict(db: SQLiteDatabase, conflict: SyncConflictStore.Conflict) {
        val values = ContentValues().apply {
            put("kind", conflict.kind)
            put("id", conflict.id)
            put("local_json", conflict.localJson)
            put("remote_json", conflict.remoteJson)
            put("local_revision", conflict.localRevision)
            put("remote_revision", conflict.remoteRevision)
            put("detected_at", conflict.detectedAt)
            put("local_title", conflict.localTitle)
            put("local_preview", conflict.localPreview)
            put("remote_title", conflict.remoteTitle)
            put("remote_body", conflict.remoteBody)
            put("remote_preview", conflict.remotePreview)
        }
        db.insertWithOnConflict("sync_conflicts", null, values, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun conflictFromCursor(cursor: Cursor): SyncConflictStore.Conflict = SyncConflictStore.Conflict(
        kind = cursor.getString(0),
        id = cursor.getString(1),
        localJson = cursor.getString(2),
        remoteJson = cursor.getString(3),
        localRevision = cursor.getLong(4),
        remoteRevision = cursor.getLong(5),
        detectedAt = cursor.getLong(6),
        localTitle = cursor.getString(7),
        localPreview = cursor.getString(8),
        remoteTitle = cursor.getString(9),
        remoteBody = cursor.getString(10),
        remotePreview = cursor.getString(11),
    )

    @Synchronized
    override fun load(): Result<List<SyncConflictStore.Conflict>> {
        return try {
            val items = ArrayList<SyncConflictStore.Conflict>()
            helper.readableDatabase.rawQuery(
                "SELECT kind, id, local_json, remote_json, local_revision, remote_revision, detected_at, local_title, local_preview, remote_title, remote_body, remote_preview FROM sync_conflicts ORDER BY detected_at ASC, kind ASC, id ASC",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) items.add(conflictFromCursor(cursor))
            }
            Result.success(items)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步冲突 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun record(conflict: SyncConflictStore.Conflict): Result<Unit> {
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                insertConflict(db, conflict)
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步冲突 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun resolve(kind: String, id: String): Result<Unit> {
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                db.delete("sync_conflicts", "kind = ? AND id = ?", arrayOf(kind, id))
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步冲突 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    companion object {
        const val DB_NAME = "sync_conflicts.db"
        const val DB_VERSION = 1
    }
}
