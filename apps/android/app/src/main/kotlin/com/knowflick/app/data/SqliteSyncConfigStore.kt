package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import java.io.File

/**
 * Android 本地存储 SQLite 化：同步配置（WebDAV 地址/账号/设备标识）。
 *
 * 表 `sync_config` 单行（id=1）；首次启动无行时从旧 `store/sync-config.json` 自动导入。
 * 密码/加密口令仍只保存在 Keystore 凭据存储，不进这里。
 */
class SqliteSyncConfigStore(
    context: Context,
    private val legacyDir: File,
) : SyncConfigSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS sync_config (
                    id INTEGER PRIMARY KEY CHECK (id = 1),
                    base_url TEXT NOT NULL,
                    username TEXT NOT NULL,
                    device_id TEXT NOT NULL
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
            val exists = db.rawQuery("SELECT 1 FROM sync_config WHERE id = 1", null).use { c -> c.moveToFirst() }
            if (exists) return
            val legacy = SyncConfigStore(legacyDir).load().getOrNull() ?: return
            if (legacy.baseUrl.isBlank() && legacy.username.isBlank() && legacy.deviceId.isBlank()) return
            insertConfig(db, legacy)
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在。
        }
    }

    private fun insertConfig(db: SQLiteDatabase, config: SyncConfigStore.Config) {
        val values = ContentValues().apply {
            put("id", 1)
            put("base_url", config.baseUrl)
            put("username", config.username)
            put("device_id", config.deviceId)
        }
        db.insertWithOnConflict("sync_config", null, values, SQLiteDatabase.CONFLICT_REPLACE)
    }

    @Synchronized
    override fun load(): Result<SyncConfigStore.Config> {
        return try {
            helper.readableDatabase.rawQuery(
                "SELECT base_url, username, device_id FROM sync_config WHERE id = 1", null,
            ).use { cursor ->
                if (!cursor.moveToFirst()) return Result.success(SyncConfigStore.Config())
                Result.success(
                    SyncConfigStore.Config(
                        baseUrl = cursor.getString(0),
                        username = cursor.getString(1),
                        deviceId = cursor.getString(2),
                    ),
                )
            }
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步配置 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun save(config: SyncConfigStore.Config): Result<Unit> {
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                insertConfig(db, config)
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步配置 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    companion object {
        const val DB_NAME = "sync_config.db"
        const val DB_VERSION = 1
    }
}
