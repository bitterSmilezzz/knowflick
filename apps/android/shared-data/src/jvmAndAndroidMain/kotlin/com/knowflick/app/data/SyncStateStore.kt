package com.knowflick.app.data

import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

/**
 * 安卓侧同步状态（P3-5.3 前置）。
 *
 * 对应桌面的三张表：`sync_state`（每实体版本/基线/脏标记）、`sync_seen_shards`（回执）。
 * 桌面用 SQLite；安卓只有一个文件——设备上实体规模是「笔记」这一档，同步又是单进程串行，
 * 文件足够，也与现有 [NoteStorage] 的单文件做法一致。
 *
 * 语义严格照桌面 `sync_state.go`：
 *  - **本端写一律置脏**：脏标记是「有未同步改动」的唯一凭据；
 *  - **版本只增不减**：修订号不是时间戳，回退会让历史与基线全部错位；
 *  - **确认同步时同时写基线**：只清脏不记基线，下次拉取认不出已越过的旧版本。
 */
class SyncStateStore(private val baseDir: File) {

    init {
        baseDir.mkdirs()
    }

    /** 一个实体的同步状态，与桌面 sync_state 行一一对应。 */
    data class Entity(
        val kind: String,
        val id: String,
        /** 本端每实体递增；不是时间戳。 */
        val revision: Long,
        /** 最近一次与远端对齐的版本；null = 还没对齐过。 */
        val syncedRevision: Long?,
        /** 上次共同内容的指纹；空串 = 没有基线。 */
        val baseFingerprint: String,
        val localDirty: Boolean,
        val deletedAt: Long?,
    )

    /** 整份状态：实体 + 回执。 */
    data class Snapshot(
        val entities: Map<String, Entity> = emptyMap(),
        val seenShards: List<String> = emptyList(),
    )

    private val file: File get() = File(baseDir, FILE_NAME)

    /**
     * 读全部状态。文件损坏返回失败而不是空表——
     * 空表会让同步以为什么都没改过，进而漏推全部本地内容。
     */
    fun load(): Result<Snapshot> {
        if (!file.exists()) return Result.success(Snapshot())
        return try {
            val root = Json.parseToJsonElement(file.readText()) as? JsonObject
                ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            val entities = mutableMapOf<String, Entity>()
            val rawEntities = root["entities"] as? JsonObject
            if (rawEntities != null) {
                for ((key, value) in rawEntities) {
                    val obj = value as? JsonObject ?: continue
                    val kind = obj["kind"]?.jsonPrimitive?.content ?: continue
                    val id = obj["id"]?.jsonPrimitive?.content ?: continue
                    entities[key] = Entity(
                        kind = kind,
                        id = id,
                        revision = longOf(obj["revision"]) ?: 1,
                        syncedRevision = longOf(obj["syncedRevision"]),
                        baseFingerprint = textOf(obj["baseFingerprint"]) ?: "",
                        localDirty = textOf(obj["localDirty"])?.toBoolean() ?: false,
                        deletedAt = longOf(obj["deletedAt"]),
                    )
                }
            }
            val seen = (root["seenShards"] as? JsonArray)
                ?.mapNotNull { (it as? JsonPrimitive)?.content }
                ?.filter { it.isNotBlank() }
                ?: emptyList()
            Result.success(Snapshot(entities, seen))
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    /**
     * 推进一个实体的版本并置脏（本端写入后调用）。
     *
     * 首次出现从 1 开始，与桌面 ensureSyncState「无行即 rev=1」一致。
     */
    @Synchronized
    fun touch(kind: String, id: String, tombstone: TombstoneUpdate = TombstoneUpdate.KEEP): Result<Long> {
        val snapshot = load().getOrElse { return Result.failure(it) }
        val key = keyOf(kind, id)
        val existing = snapshot.entities[key]
        val next = if (existing == null) {
            Entity(kind, id, revision = 1, syncedRevision = null, baseFingerprint = "", localDirty = true, deletedAt = tombstone.resolve(null))
        } else {
            existing.copy(revision = existing.revision + 1, localDirty = true, deletedAt = tombstone.resolve(existing.deletedAt))
        }
        val entities = snapshot.entities + (key to next)
        if (!write(entities, snapshot.seenShards)) return Result.failure(IllegalStateException(WRITE_MESSAGE))
        return Result.success(next.revision)
    }

    /**
     * 确认某个实体已与远端对齐：写回版本、基线、删除态，并清脏。
     *
     * 只清脏不记基线时，下次拉取认不出「本端已越过的那一版」——
     * 桌面 JudgeShard 第 1 步就靠这个基线。
     *
     * 与桌面 applyShard 的 sync_state upsert 一一对应：
     *  - revision = MAX(本端版本, 远端版本)：版本只增不减；
     *  - synced_revision = 远端版本；
     *  - base_fingerprint = 远端内容的指纹；
     *  - deleted_at = 远端删除态（墓碑必须一起落地，否则另一端会再删一次）；
     *  - local_dirty = 0。
     *
     * [deletedAt] 不传时按「远端没有墓碑」处理，清空本端记录——
     * 桌面写入的也是 excluded.deleted_at，语义一致。
     */
    @Synchronized
    fun acknowledge(
        kind: String,
        id: String,
        syncedRevision: Long,
        baseFingerprint: String,
        /**
         * 远端的删除态。
         *
         * null 有两种含义，必须分开：
         *  - `KEEP`：**保持本端现有墓碑不变**（推送后确认时用——本机刚删的笔记不能被自己抹掉墓碑）；
         *  - `SET(null)`：明确写入「没有墓碑」（拉到远端的恢复时用——另一端恢复了，本机也得跟着恢复）。
         * 所以这里不用裸 null，而是用一个显式类型。
         */
        deletedAt: TombstoneUpdate = TombstoneUpdate.KEEP,
    ): Result<Entity> {
        val snapshot = load().getOrElse { return Result.failure(it) }
        val key = keyOf(kind, id)
        val existing = snapshot.entities[key]
        val next = if (existing == null) {
            // 远端先到、本端从未写过：仍要落一行，否则下一次推送不知道基线在哪。
            Entity(kind, id, revision = syncedRevision, syncedRevision = syncedRevision,
                baseFingerprint = baseFingerprint, localDirty = false,
                deletedAt = deletedAt.resolve(existing?.deletedAt))
        } else {
            existing.copy(
                revision = maxOf(existing.revision, syncedRevision),
                syncedRevision = syncedRevision,
                baseFingerprint = baseFingerprint,
                localDirty = false,
                deletedAt = deletedAt.resolve(existing.deletedAt),
            )
        }
        if (!write(snapshot.entities + (key to next), snapshot.seenShards)) {
            return Result.failure(IllegalStateException(WRITE_MESSAGE))
        }
        return Result.success(next)
    }

    /**
     * 墓碑的更新方式：保持现状、明确置空、明确写入时间。
     *
     * 为什么不用裸 null：null 既可能表示「远端没有墓碑」，也可能表示「这次不碰墓碑」，
     * 两者在推送与拉取两条路上含义相反——混用会在拉取后把本机的墓碑悄悄抹掉，
     * 于是删除不传播、笔记又冒出来。
     */
    sealed class TombstoneUpdate {
        /** 保持本端现有墓碑不变（普通内容编辑）。 */
        object KEEP : TombstoneUpdate()

        /** 明确写入某个删除时间；null 表示「明确没有墓碑」。 */
        data class SET(val value: Long?) : TombstoneUpdate()

        /** 明确清空墓碑（回收站恢复）。 */
        object CLEAR : TombstoneUpdate()

        /**
         * 按当前值算出新值。
         *
         * 这是**纯函数**，规则本体在桌面 `ResolveTombstone`，这里复刻并用
         * `sync-tombstone-vectors.json` 回放钉住——写错时两端都不报错，
         * 只是删除静默失效、或编辑把墓碑抹掉（本轮真踩过）。
         */
        fun resolve(current: Long?): Long? = when (this) {
            is KEEP -> current
            is SET -> value
            is CLEAR -> null
        }
    }

    /** 一条删除态向量：给处置方式与现有墓碑，核对算出来的新墓碑。 */
    data class TombstoneVector(
        val name: String,
        val mode: String,
        val setValue: Long,
        val currentValid: Boolean,
        val current: Long,
        val expectValid: Boolean,
        val expect: Long,
    ) {
        /** 算出本端这条向量的结果，供对拍断言。 */
        fun actual(): Long? {
            val update = when (mode) {
                "keep" -> TombstoneUpdate.KEEP
                "clear" -> TombstoneUpdate.CLEAR
                else -> TombstoneUpdate.SET(setValue)
            }
            return update.resolve(if (currentValid) current else null)
        }
    }

    /** 回执：这份分片本端处理过（重放保护）。 */
    @Synchronized
    fun rememberShard(name: String): Result<Unit> {
        if (name.isBlank()) return Result.success(Unit)
        val snapshot = load().getOrElse { return Result.failure(it) }
        val seen = snapshot.seenShards.toMutableSet()
        if (!seen.add(name)) return Result.success(Unit)
        val trimmed = if (seen.size <= SeenShardsRetention) {
            seen.sorted()
        } else {
            seen.sorted().takeLast(SeenShardsRetention)
        }
        if (!write(snapshot.entities, trimmed)) return Result.failure(IllegalStateException(WRITE_MESSAGE))
        return Result.success(Unit)
    }

    /** 这份分片是否处理过。 */
    @Synchronized
    fun hasSeenShard(name: String): Result<Boolean> = load().map { it.seenShards.contains(name) }

    private fun write(entities: Map<String, Entity>, seen: List<String>): Boolean {
        val payload = buildJsonObject {
            put("version", JsonPrimitive(FILE_VERSION))
            put("entities", buildJsonObject {
                for ((key, entity) in entities) {
                    put(key, buildJsonObject {
                        put("kind", JsonPrimitive(entity.kind))
                        put("id", JsonPrimitive(entity.id))
                        put("revision", JsonPrimitive(entity.revision))
                        entity.syncedRevision?.let { put("syncedRevision", JsonPrimitive(it)) }
                        put("baseFingerprint", JsonPrimitive(entity.baseFingerprint))
                        put("localDirty", JsonPrimitive(entity.localDirty))
                        entity.deletedAt?.let { put("deletedAt", JsonPrimitive(it)) }
                    })
                }
            })
            put("seenShards", buildJsonArray { seen.forEach { add(JsonPrimitive(it)) } })
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            // renameTo 失败会返回 false 而不是抛异常：不检查它等于假装写完。
            temp.renameTo(file)
        } catch (_: Exception) {
            temp.delete()
            false
        }
    }

    private fun longOf(element: JsonElement?): Long? {
        val primitive = element as? JsonPrimitive ?: return null
        return primitive.content.toLongOrNull()
    }

    private fun textOf(element: JsonElement?): String? {
        val primitive = element as? JsonPrimitive ?: return null
        return primitive.content
    }

    companion object {
        const val FILE_NAME = "sync-state.json"
        const val FILE_VERSION = 1
        const val SeenShardsRetention = 20000
        const val CORRUPT_MESSAGE = "同步状态文件损坏，已停止读写；请检查 store/sync-state.json。"
        const val WRITE_MESSAGE = "同步状态写入失败；本次改动可能不会被同步。"

        fun keyOf(kind: String, id: String): String = kind + "/" + id
    }
}