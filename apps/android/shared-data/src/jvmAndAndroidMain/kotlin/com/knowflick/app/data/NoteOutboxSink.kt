package com.knowflick.app.data

/** 离线待回传队列存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface NoteOutboxSink {
    fun pendingIds(): Result<List<String>>
    fun countOrError(): Int
    fun markDirty(noteId: String): Boolean
    fun clear(): Boolean
}
