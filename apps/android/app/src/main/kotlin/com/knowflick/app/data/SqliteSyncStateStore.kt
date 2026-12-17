package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import java.io.File

/**
 * Android 本地存储 SQLite 化第三步：同步状态（实体版本/基线/墓碑 + 已处理分片回执）。
 *
 * 表 `sync_entities` 与 `sync_seen_shards`；首次启动为空时从旧的 `store/sync-state.json`
 * 自动导入（失败保留旧文件）。语义逐条照 JSON 版：touch 置脏并递增版本、acknowledge 写基线
 * 清脏且版本只增不减、墓碑按 TombstoneUpdate 解析、回执去重并按保留上限截断。
 */
class SqliteSyncStateStore(
    context: Context,
    private val legacyDir: File,
) : SyncStateSink {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS sync_entities (
                    entity_key TEXT PRIMARY KEY,
                    kind TEXT NOT NULL,
                    entity_id TEXT NOT NULL,
                    revision INTEGER NOT NULL,
                    synced_revision INTEGER,
                    base_fingerprint TEXT NOT NULL,
                    local_dirty INTEGER NOT NULL,
                    deleted_at INTEGER
                )""",
            )
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS sync_seen_shards (
                    name TEXT PRIMARY KEY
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
            val entitiesCount = db.rawQuery("SELECT COUNT(*) FROM sync_entities", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            val seenCount = db.rawQuery("SELECT COUNT(*) FROM sync_seen_shards", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            if (entitiesCount > 0 || seenCount > 0) return
            val legacy = SyncStateStore(legacyDir).load().getOrNull() ?: return
            if (legacy.entities.isEmpty() && legacy.seenShards.isEmpty()) return
            db.beginTransaction()
            try {
                for (entity in legacy.entities.values) {
                    insertEntity(db, entity)
                }
                for (name in legacy.seenShards) {
                    db.insertWithOnConflict(
                        "sync_seen_shards", null,
                        ContentValues().apply { put("name", name) },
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

    private fun entityFromCursor(cursor: Cursor): SyncStateStore.Entity = SyncStateStore.Entity(
        kind = cursor.getString(1),
        id = cursor.getString(2),
        revision = cursor.getLong(3),
        syncedRevision = if (cursor.isNull(4)) null else cursor.getLong(4),
        baseFingerprint = cursor.getString(5),
        localDirty = cursor.getInt(6) != 0,
        deletedAt = if (cursor.isNull(7)) null else cursor.getLong(7),
    )

    private fun readEntity(db: SQLiteDatabase, key: String): SyncStateStore.Entity? {
        db.rawQuery(
            "SELECT entity_key, kind, entity_id, revision, synced_revision, base_fingerprint, local_dirty, deleted_at FROM sync_entities WHERE entity_key = ?",
            arrayOf(key),
        ).use { cursor ->
            if (!cursor.moveToFirst()) return null
            return entityFromCursor(cursor)
        }
    }

    private fun insertEntity(db: SQLiteDatabase, entity: SyncStateStore.Entity) {
        val values = ContentValues().apply {
            put("entity_key", SyncStateStore.keyOf(entity.kind, entity.id))
            put("kind", entity.kind)
            put("entity_id", entity.id)
            put("revision", entity.revision)
            entity.syncedRevision?.let { put("synced_revision", it) } ?: putNull("synced_revision")
            put("base_fingerprint", entity.baseFingerprint)
            put("local_dirty", if (entity.localDirty) 1 else 0)
            entity.deletedAt?.let { put("deleted_at", it) } ?: putNull("deleted_at")
        }
        db.insertWithOnConflict("sync_entities", null, values, SQLiteDatabase.CONFLICT_REPLACE)
    }

    @Synchronized
    override fun load(): Result<SyncStateStore.Snapshot> {
        return try {
            val db = helper.readableDatabase
            val entities = LinkedHashMap<String, SyncStateStore.Entity>()
            db.rawQuery(
                "SELECT entity_key, kind, entity_id, revision, synced_revision, base_fingerprint, local_dirty, deleted_at FROM sync_entities ORDER BY entity_key",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) {
                    entities[cursor.getString(0)] = entityFromCursor(cursor)
                }
            }
            val seen = ArrayList<String>()
            db.rawQuery("SELECT name FROM sync_seen_shards ORDER BY name", null).use { cursor ->
                while (cursor.moveToNext()) seen.add(cursor.getString(0))
            }
            Result.success(SyncStateStore.Snapshot(entities = entities, seenShards = seen))
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步状态 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun touch(
        kind: String,
        id: String,
        tombstone: SyncStateStore.TombstoneUpdate,
    ): Result<Long> {
        return try {
            val db = helper.writableDatabase
            var revision = 0L
            db.beginTransaction()
            try {
                val key = SyncStateStore.keyOf(kind, id)
                val existing = readEntity(db, key)
                val next = if (existing == null) {
                    SyncStateStore.Entity(
                        kind = kind,
                        id = id,
                        revision = 1,
                        syncedRevision = null,
                        baseFingerprint = "",
                        localDirty = true,
                        deletedAt = tombstone.resolve(null),
                    )
                } else {
                    existing.copy(
                        revision = existing.revision + 1,
                        localDirty = true,
                        deletedAt = tombstone.resolve(existing.deletedAt),
                    )
                }
                insertEntity(db, next)
                revision = next.revision
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(revision)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步状态 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun acknowledge(
        kind: String,
        id: String,
        syncedRevision: Long,
        baseFingerprint: String,
        deletedAt: SyncStateStore.TombstoneUpdate,
    ): Result<SyncStateStore.Entity> {
        return try {
            val db = helper.writableDatabase
            var next: SyncStateStore.Entity? = null
            db.beginTransaction()
            try {
                val key = SyncStateStore.keyOf(kind, id)
                val existing = readEntity(db, key)
                next = if (existing == null) {
                    SyncStateStore.Entity(
                        kind = kind,
                        id = id,
                        revision = syncedRevision,
                        syncedRevision = syncedRevision,
                        baseFingerprint = baseFingerprint,
                        localDirty = false,
                        deletedAt = deletedAt.resolve(null),
                    )
                } else {
                    existing.copy(
                        revision = maxOf(existing.revision, syncedRevision),
                        syncedRevision = syncedRevision,
                        baseFingerprint = baseFingerprint,
                        localDirty = false,
                        deletedAt = deletedAt.resolve(existing.deletedAt),
                    )
                }
                insertEntity(db, next!!)
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(next!!)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步状态 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun rememberShard(name: String): Result<Unit> {
        if (name.isBlank()) return Result.success(Unit)
        return try {
            val db = helper.writableDatabase
            db.beginTransaction()
            try {
                db.insertWithOnConflict(
                    "sync_seen_shards", null,
                    ContentValues().apply { put("name", name) },
                    SQLiteDatabase.CONFLICT_IGNORE,
                )
                val count = db.rawQuery("SELECT COUNT(*) FROM sync_seen_shards", null).use { c ->
                    if (c.moveToFirst()) c.getInt(0) else 0
                }
                if (count > SyncStateStore.SeenShardsRetention) {
                    db.execSQL(
                        "DELETE FROM sync_seen_shards WHERE name NOT IN (SELECT name FROM sync_seen_shards ORDER BY name DESC LIMIT ?)",
                        arrayOf(SyncStateStore.SeenShardsRetention),
                    )
                }
                db.setTransactionSuccessful()
            } finally {
                db.endTransaction()
            }
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步状态 SQLite 写入失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun hasSeenShard(name: String): Result<Boolean> {
        return try {
            val exists = helper.readableDatabase.rawQuery(
                "SELECT 1 FROM sync_seen_shards WHERE name = ? LIMIT 1", arrayOf(name),
            ).use { cursor -> cursor.moveToFirst() }
            Result.success(exists)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("同步状态 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    companion object {
        const val DB_NAME = "sync_state.db"
        const val DB_VERSION = 1
    }
}
