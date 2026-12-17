package com.knowflick.app.data

/** 同步配置存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface SyncConfigSink {
    fun load(): Result<SyncConfigStore.Config>
    fun save(config: SyncConfigStore.Config): Result<Unit>
}
