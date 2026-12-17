package com.knowflick.app.data

/** 同步冲突副本存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface SyncConflictSink {
    fun load(): Result<List<SyncConflictStore.Conflict>>
    fun record(conflict: SyncConflictStore.Conflict): Result<Unit>
    fun resolve(kind: String, id: String): Result<Unit>
}
