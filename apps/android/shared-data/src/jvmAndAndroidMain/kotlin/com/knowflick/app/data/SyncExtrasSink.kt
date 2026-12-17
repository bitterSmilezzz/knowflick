package com.knowflick.app.data

/**
 * 同步扩展实体缓存的存储接口：Android 宿主可用 SQLite 实现，JSON 实现用于测试/迁移。
 */
interface SyncExtrasSink {
    fun load(): Result<List<SyncExtrasStore.Item>>
    fun upsert(kind: String, id: String, rawJson: String, revision: Long, updatedAt: Long): Result<List<SyncExtrasStore.Item>>
}
