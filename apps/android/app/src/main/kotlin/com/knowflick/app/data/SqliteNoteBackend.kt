package com.knowflick.app.data

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteView
import java.io.File
import org.json.JSONArray

/**
 * Android 本地存储 SQLite 化：笔记权威副本（笔记当前态 + 全部修订）。
 *
 * 表 `notes_local` 与 `note_revisions`（seq 保留列表顺序）；整库写入在同一事务里替换，
 * 等价于 JSON 版的单文件原子提交。首次启动表为空时从旧 `notes.local.json` 自动导入。
 */
class SqliteNoteBackend(
    context: Context,
    private val legacyDir: File,
) : NoteBackend {

    private val helper = object : SQLiteOpenHelper(context.applicationContext, DB_NAME, null, DB_VERSION) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS notes_local (
                    id TEXT PRIMARY KEY,
                    seq INTEGER NOT NULL,
                    title TEXT NOT NULL,
                    body_md TEXT NOT NULL,
                    notebook TEXT,
                    tags_json TEXT NOT NULL,
                    is_pinned INTEGER NOT NULL,
                    is_favorite INTEGER NOT NULL,
                    archived_at INTEGER,
                    source_material_id TEXT,
                    current_revision INTEGER NOT NULL,
                    created_at INTEGER NOT NULL,
                    updated_at INTEGER NOT NULL,
                    is_deleted INTEGER NOT NULL,
                    deleted_at INTEGER,
                    exclude_from_profile INTEGER NOT NULL
                )""",
            )
            db.execSQL(
                """CREATE TABLE IF NOT EXISTS note_revisions (
                    seq INTEGER PRIMARY KEY AUTOINCREMENT,
                    note_id TEXT NOT NULL,
                    revision INTEGER NOT NULL,
                    title TEXT NOT NULL,
                    body_md TEXT NOT NULL,
                    saved_at INTEGER NOT NULL,
                    UNIQUE(note_id, revision)
                )""",
            )
        }

        override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit
    }

    init {
        migrateLegacyJsonIfNeeded()
    }

    private fun encodeTags(tags: List<String>): String {
        val array = JSONArray()
        for (tag in tags) array.put(tag)
        return array.toString()
    }

    private fun decodeTags(raw: String): List<String> {
        val array = JSONArray(raw)
        return (0 until array.length()).mapNotNull { array.optString(it).takeIf { value -> value.isNotEmpty() } }
    }

    private fun migrateLegacyJsonIfNeeded() {
        try {
            val db = helper.writableDatabase
            val count = db.rawQuery("SELECT COUNT(*) FROM notes_local", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else 0
            }
            if (count > 0) return
            val legacy = NoteStorage(legacyDir).snapshot()
            if (legacy.error != null || (legacy.notes.isEmpty() && legacy.revisions.isEmpty())) return
            writeToDb(db, legacy.notes, legacy.revisions)
        } catch (_: Exception) {
            // 迁移失败不阻塞启动；旧 JSON 仍在。
        }
    }

    private fun writeToDb(db: SQLiteDatabase, notes: List<NoteView>, revisions: List<NoteRevision>): Boolean {
        db.beginTransaction()
        return try {
            db.delete("notes_local", null, null)
            db.delete("note_revisions", null, null)
            for ((index, note) in notes.withIndex()) {
                val values = ContentValues().apply {
                    put("id", note.id)
                    put("seq", index)
                    put("title", note.title)
                    put("body_md", note.bodyMd)
                    note.notebook?.let { put("notebook", it) } ?: putNull("notebook")
                    put("tags_json", encodeTags(note.tags))
                    put("is_pinned", if (note.isPinned) 1 else 0)
                    put("is_favorite", if (note.isFavorite) 1 else 0)
                    note.archivedAt?.let { put("archived_at", it) } ?: putNull("archived_at")
                    note.sourceMaterialId?.let { put("source_material_id", it) } ?: putNull("source_material_id")
                    put("current_revision", note.currentRevision)
                    put("created_at", note.createdAt)
                    put("updated_at", note.updatedAt)
                    put("is_deleted", if (note.isDeleted) 1 else 0)
                    note.deletedAt?.let { put("deleted_at", it) } ?: putNull("deleted_at")
                    put("exclude_from_profile", if (note.excludeFromProfile) 1 else 0)
                }
                db.insertOrThrow("notes_local", null, values)
            }
            for (revision in revisions) {
                val values = ContentValues().apply {
                    put("note_id", revision.noteId)
                    put("revision", revision.revision)
                    put("title", revision.title)
                    put("body_md", revision.bodyMd)
                    put("saved_at", revision.savedAt)
                }
                db.insertWithOnConflict("note_revisions", null, values, SQLiteDatabase.CONFLICT_IGNORE)
            }
            db.setTransactionSuccessful()
            true
        } catch (_: Exception) {
            false
        } finally {
            db.endTransaction()
        }
    }

    private fun noteFromCursor(cursor: Cursor): NoteView = NoteView(
        id = cursor.getString(0),
        title = cursor.getString(1),
        bodyMd = cursor.getString(2),
        notebook = if (cursor.isNull(3)) null else cursor.getString(3),
        tags = decodeTags(cursor.getString(4)),
        isPinned = cursor.getInt(5) != 0,
        isFavorite = cursor.getInt(6) != 0,
        archivedAt = if (cursor.isNull(7)) null else cursor.getLong(7),
        sourceMaterialId = if (cursor.isNull(8)) null else cursor.getString(8),
        currentRevision = cursor.getLong(9),
        createdAt = cursor.getLong(10),
        updatedAt = cursor.getLong(11),
        isDeleted = cursor.getInt(12) != 0,
        deletedAt = if (cursor.isNull(13)) null else cursor.getLong(13),
        excludeFromProfile = cursor.getInt(14) != 0,
    )

    @Synchronized
    override fun read(): Result<NoteBackend.Document> {
        return try {
            val db = helper.readableDatabase
            val notes = ArrayList<NoteView>()
            db.rawQuery(
                """SELECT id, title, body_md, notebook, tags_json, is_pinned, is_favorite, archived_at,
                          source_material_id, current_revision, created_at, updated_at, is_deleted, deleted_at, exclude_from_profile
                   FROM notes_local ORDER BY seq""",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) notes.add(noteFromCursor(cursor))
            }
            val revisions = ArrayList<NoteRevision>()
            db.rawQuery(
                "SELECT note_id, revision, title, body_md, saved_at FROM note_revisions ORDER BY seq",
                null,
            ).use { cursor ->
                while (cursor.moveToNext()) {
                    revisions.add(
                        NoteRevision(
                            noteId = cursor.getString(0),
                            revision = cursor.getLong(1),
                            title = cursor.getString(2),
                            bodyMd = cursor.getString(3),
                            savedAt = cursor.getLong(4),
                        ),
                    )
                }
            }
            Result.success(NoteBackend.Document(notes, revisions))
        } catch (error: Exception) {
            Result.failure(IllegalStateException("笔记 SQLite 读取失败：${error.message ?: "未知错误"}"))
        }
    }

    @Synchronized
    override fun write(notes: List<NoteView>, revisions: List<NoteRevision>): String? {
        return try {
            if (writeToDb(helper.writableDatabase, notes, revisions)) {
                null
            } else {
                "笔记 SQLite 写入失败：事务提交失败"
            }
        } catch (error: Exception) {
            "笔记 SQLite 写入失败：${error.message ?: "未知错误"}"
        }
    }

    companion object {
        const val DB_NAME = "notes.db"
        const val DB_VERSION = 1
    }
}
