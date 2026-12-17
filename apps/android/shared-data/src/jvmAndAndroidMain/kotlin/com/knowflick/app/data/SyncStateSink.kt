package com.knowflick.app.data

/** 同步状态存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface SyncStateSink {
    fun load(): Result<SyncStateStore.Snapshot>
    fun touch(
        kind: String,
        id: String,
        tombstone: SyncStateStore.TombstoneUpdate = SyncStateStore.TombstoneUpdate.KEEP,
    ): Result<Long>
    fun acknowledge(
        kind: String,
        id: String,
        syncedRevision: Long,
        baseFingerprint: String,
        deletedAt: SyncStateStore.TombstoneUpdate = SyncStateStore.TombstoneUpdate.KEEP,
    ): Result<SyncStateStore.Entity>
    fun rememberShard(name: String): Result<Unit>
    fun hasSeenShard(name: String): Result<Boolean>
}
