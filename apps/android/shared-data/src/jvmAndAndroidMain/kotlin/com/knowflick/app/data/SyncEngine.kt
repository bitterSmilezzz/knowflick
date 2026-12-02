package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步编排（P3-5.3）：把判据、分片协议、同步状态与传输四层接起来。
 *
 * 与桌面 `internal/library/sync_engine.go` 同一套语义：
 *  - **推送**：只推脏实体；远端已有同名分片就跳过（同步不是备份）；
 *  - **拉取**：按**数值修订**排序处理同一实体（字典序会把 r10 排到 r9 前）；
 *  - **下载后校验**：分片内容与文件名必须一致，否则报错——
 *    远端目录里可能有别的工具放的杂项文件，不该让它们改坏本机；
 *  - **回执**：处理过的分片记进回执，重放时安静跳过。
 */
class SyncEngine(
    private val adapter: WebDavSyncAdapter,
    private val state: SyncStateStore,
    private val device: String,
    /** 落盘用；应用远端内容时写进本机的权威副本。 */
    private val storage: NoteStorage? = null,
    /** 冲突副本的落盘处；没有它时冲突只计数不留内容。 */
    private val conflictStore: SyncConflictStore? = null,
) {

    /** 一次推送的回执。 */
    data class PushResult(
        val uploaded: Int = 0,
        val skipped: Int = 0,
        val shards: List<String> = emptyList(),
    )

    /** 一次拉取的回执。 */
    data class PullResult(
        val applied: Int = 0,
        val conflicts: Int = 0,
        val skipped: Int = 0,
        val shards: List<String> = emptyList(),
    )

    /**
     * 推送本机脏实体。
     *
     * 只推脏的：脏标记是「本机有未同步改动」的唯一凭据。
     * 远端已有同名分片就跳过——重复上传既慢又会让回执语义变糊。
     */
    fun push(notes: List<NoteView>): Result<PushResult> {
        val snapshot = state.load().getOrElse { return Result.failure(it) }
        val remote = adapter.list().getOrElse { return Result.failure(it) }
        val existing = remote.objects.map { it.name }.toSet()
        var uploaded = 0
        var skipped = 0
        val shards = mutableListOf<String>()
        for (note in notes) {
            val entity = snapshot.entities[SyncStateStore.keyOf("note", note.id)] ?: continue
            // 不脏就不推：同步传变化，不是传全量。
            if (!entity.localDirty) {
                skipped++
                continue
            }
            val payload = SyncShardProtocol.encodeNote(note.toShardEntity())
            val body = SyncShardProtocol.ShardBody(
                kind = "note",
                id = note.id,
                revision = entity.revision,
                deletedAt = entity.deletedAt,
                originDevice = device,
                base = entity.baseFingerprint,
                payload = payload,
            )
            val bytes = SyncShardProtocol.encode(body)
            val name = SyncShardProtocol.shardName(body, bytes)
            if (existing.contains(name)) {
                skipped++
            } else {
                adapter.upload(WebDavSyncAdapter.ObjectRef(name), bytes)
                    .getOrElse { return Result.failure(it) }
                uploaded++
                shards.add(name)
            }
            // 确认推送：记基线并清脏，否则这个改动会被反复推。
            // 墓碑**保持不变**：本机刚删的笔记不能被自己确认动作抹掉墓碑，
            // 否则下一轮拉取时本端会以为「这篇还活着」。
            state.acknowledge(
                "note", note.id, entity.revision, SyncShardProtocol.digest(payload),
                SyncStateStore.TombstoneUpdate.KEEP,
            ).getOrElse { return Result.failure(it) }
        }
        return Result.success(PushResult(uploaded, skipped, shards))
    }

    /**
     * 拉取并应用远端分片。
     *
     * 每一份都要下载后**校验内容与文件名一致**；不一致就报错，不写进本机。
     *
     * 应用走 [SyncJudgement]：四步判据只写一份（在桌面），安卓这份由黄金向量守着。
     */
    fun pull(localNotes: List<NoteView>, now: Long = System.currentTimeMillis()): Result<PullResult> {
        val page = adapter.list().getOrElse { return Result.failure(it) }
        // 排序必须按 **kind → 实体 id → 数值修订**，与桌面 `sync_engine.go` 同一口径。
        //
        // 不能直接按分片名排：同一实体的分片名里带修订号，字典序会把
        // `r10` 排在 `r9` 前面（实测那样会让旧内容盖掉新内容）。
        // 二级按修订号排也不行——同一实体的分片名各不相同，永远走不到二级比较。
        val ordered = page.objects.sortedWith(
            compareBy<WebDavSyncAdapter.ObjectRef>({ it.kindOf() }, { it.entityIdOf() }, { it.revisionOf() })
        )
        var applied = 0
        var conflictCount = 0
        var skipped = 0
        val shards = mutableListOf<String>()
        for (ref in ordered) {
            val parsed = SyncShardProtocol.parseShardName(ref.name)
            if (parsed == null) {
                skipped++
                continue
            }
            if (state.hasSeenShard(ref.name).getOrElse { false }) {
                skipped++
                continue
            }
            // 列举与下载之间被删掉是正常竞态（跳过）；其它错误要报出来。
            val downloaded = adapter.download(ref)
            if (downloaded.isFailure) {
                val error = downloaded.exceptionOrNull()!!
                if (error is WebDavSyncAdapter.Companion.NotFoundException) {
                    skipped++
                    continue
                }
                return Result.failure(error)
            }
            val bytes = downloaded.getOrThrow()
            val body = parseShardBody(bytes)
            if (body == null) {
                // 解析不出来就跳过：远端可能有别的工具放的杂项文件，不该让它们改坏本机。
                skipped++
                continue
            }
            // 校验：内容与文件名必须一致。
            if (body.kind != parsed.kind || body.id.isEmpty() || body.revision != parsed.revision) {
                return Result.failure(IllegalStateException("同步分片 ${ref.name} 的内容与文件名不一致"))
            }
            // 本端内容**每片重读**：入参是本机笔记列表，但它可能比盘上旧
            // （同步过程中别的路径改过库）。判据拿过期内容比对会把
            // 「本端已改」看成「本端没有」，进而把远端旧版本应用进来。
            val liveNotes = storage?.snapshot()?.notes ?: localNotes
            val local = liveNotes.firstOrNull { it.id == body.id }
            val localPayload = local?.let { SyncShardProtocol.encodeNote(it.toShardEntity()) }
            // 状态**每片重读**：同一实体的后续分片要对着刚写下的基线判定。
            // 早先只在循环外读一次，于是第二片还在用过期基线——
            // 远端先来一份墓碑、随后又来一份旧内容，本机就会被旧内容复活。
            val localEntity = state.load().getOrElse { return Result.failure(it) }
                .entities[SyncStateStore.keyOf(body.kind, body.id)]
            val decision = SyncJudgement.judge(
                SyncJudgement.Input(
                    kind = body.kind,
                    id = body.id,
                    revision = body.revision,
                    deletedAt = body.deletedAt,
                    base = body.base,
                    payload = body.payload,
                    baseline = localEntity?.baseFingerprint ?: "",
                    localPayload = localPayload,
                    localDeleted = localEntity?.deletedAt != null,
                    localSyncedRevision = localEntity?.syncedRevision,
                    historyHasContent = historyHasContent(body),
                ),
            )
            // 远端那份笔记在这里解一次：冲突时要展示它，应用时也要用它。
            val remoteNote = body.payload.toNoteView()
            when (decision.action) {
                SyncJudgement.ACTION_CONFLICT -> {
                    conflictCount++
                    // 冲突要**留住远端那份内容**：只加计数的话它就没人要了，
                    // 表现是「同步说成功，另一台的改动悄悄没了」——正是规格禁止的静默选边。
                    conflictStore?.record(
                        SyncConflictStore.Conflict(
                            kind = body.kind,
                            id = body.id,
                            localJson = localPayload?.let { String(it, Charsets.UTF_8) } ?: "",
                            // 存**整份分片字节**而不是只存 payload：
                            // 「采用远端」要按分片体重放（含 revision / deletedAt / base），
                            // 只留 payload 就重放不出来，那个按钮只能假动作。
                            remoteJson = String(bytes, Charsets.UTF_8),
                            localRevision = local?.currentRevision ?: 0,
                            remoteRevision = body.revision,
                            detectedAt = now,
                            // 两份内容的可展示文本在**这里**算好：
                            // 界面只读字符串，不必自己去解 JSON（那是手写提取器最容易出错的地方）。
                            localTitle = local?.title ?: "",
                            localPreview = local?.bodyMd?.let { SyncConflictStore.preview(it) } ?: "",
                            remoteTitle = remoteNote?.title ?: "",
                            remoteBody = remoteNote?.bodyMd ?: "",
                            remotePreview = remoteNote?.bodyMd?.let { SyncConflictStore.preview(it) } ?: "",
                        ),
                    )?.getOrElse { return Result.failure(it) }
                }
                SyncJudgement.ACTION_APPLY -> {
                    if (remoteNote != null) {
                        when (val outcome = storage?.applySyncedNoteOutcome(remoteNote, now)) {
                            null, NoteStorage.NoteSyncOutcome.Applied -> Unit
                            is NoteStorage.NoteSyncOutcome.Conflict -> {
                                // 冲突：记下来并继续处理后面的分片，
                                // 不能因为一篇冲突就把整批拉取中断。
                                conflictCount++
                                conflictStore?.record(
                                    SyncConflictStore.Conflict(
                                        kind = body.kind,
                                        id = body.id,
                                        localJson = localPayload?.let { String(it, Charsets.UTF_8) } ?: "",
                                        remoteJson = String(bytes, Charsets.UTF_8),
                                        localRevision = local?.currentRevision ?: 0,
                                        remoteRevision = body.revision,
                                        detectedAt = now,
                                        localTitle = local?.title ?: "",
                                        localPreview = local?.bodyMd?.let { SyncConflictStore.preview(it) } ?: "",
                                        remoteTitle = remoteNote?.title ?: "",
                                        remoteBody = remoteNote?.bodyMd ?: "",
                                        remotePreview = remoteNote?.bodyMd?.let { SyncConflictStore.preview(it) } ?: "",
                                    ),
                                )?.getOrElse { return Result.failure(it) }
                                state.rememberShard(ref.name).getOrElse { return Result.failure(it) }
                                continue
                            }
                            is NoteStorage.NoteSyncOutcome.Failed -> {
                                return Result.failure(IllegalStateException(outcome.message))
                            }
                        }
                    }
                    applied++
                    shards.add(ref.name)
                    // 应用之后必须写回同步状态：基线、已对齐版本、删除态都要落。
                    // 不写的话本端仍然算「脏的」，下一轮又把这份内容判一次。
                    state.acknowledge(
                        body.kind,
                        body.id,
                        body.revision,
                        SyncShardProtocol.digest(body.payload),
                        SyncStateStore.TombstoneUpdate.SET(body.deletedAt),
                    ).getOrElse { return Result.failure(it) }
                }
                SyncJudgement.ACTION_ACKNOWLEDGE -> {
                    // 内容相同：确认基线，让下一轮能认出「这一版本端已越过」。
                    state.acknowledge(
                        body.kind,
                        body.id,
                        body.revision,
                        SyncShardProtocol.digest(body.payload),
                        SyncStateStore.TombstoneUpdate.SET(body.deletedAt),
                    ).getOrElse { return Result.failure(it) }
                    skipped++
                }
                else -> skipped++
            }
            state.rememberShard(ref.name).getOrElse { return Result.failure(it) }
        }
        return Result.success(PullResult(applied, conflictCount, skipped, shards))
    }

    /**
     * 远端这份内容是否在本机历史里出现过。
     *
     * 与桌面 `noteContentInLocalHistory` 同一口径：同一条笔记、同样的标题与正文
     *曾经写过，就算「共同祖先」，本端已经越过这一版，不必再应用。
     *
     * 没有存储层（纯状态测试）时一律 false——那表示「查不了历史」，
     * 判据会退回到基线比对这一步，仍然是安全的一侧。
     */
    private fun historyHasContent(body: SyncShardProtocol.ShardBody): Boolean {
        if (body.kind != "note") return false
        val store = storage ?: return false
        val remote = body.payload.toNoteView() ?: return false
        val revisions = store.snapshot().revisions
        return revisions.any {
            it.noteId == body.id && it.title == remote.title && it.bodyMd == remote.bodyMd
        }
    }

    /** 把远端分片的 payload 字节解成本机笔记。 */
    private fun ByteArray.toNoteView(): NoteView? {
        return try {
            val root = Json.parseToJsonElement(String(this, Charsets.UTF_8)) as? JsonObject ?: return null
            val id = root["id"]?.jsonPrimitive?.content ?: return null
            val tags = (root["tags"] as? kotlinx.serialization.json.JsonArray)
                ?.map { it.jsonPrimitive.content } ?: emptyList()
            NoteView(
                id = id,
                title = root["title"]?.jsonPrimitive?.content ?: "",
                bodyMd = root["bodyMd"]?.jsonPrimitive?.content ?: "",
                // 可为空的字段必须走 nullString，不能直接取 jsonPrimitive.content：
                // JsonNull 也是 JsonPrimitive，它的 content 是字面量 "null"，
                // 会把 null 读成一个叫 "null" 的笔记本名/来源素材 id。
                // 后果不只是显示难看：payload 字节变了，分片名就与桌面不同，
                // 两端从此互相看不见对方的分片（内容寻址）。
                notebook = root["notebook"].nullString(),
                tags = tags,
                isPinned = root["isPinned"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                isFavorite = root["isFavorite"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                archivedAt = root["archivedAt"].nullLong(),
                sourceMaterialId = root["sourceMaterialId"].nullString(),
                currentRevision = root["currentRevision"]?.jsonPrimitive?.content?.toLongOrNull() ?: 1,
                createdAt = root["createdAt"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0,
                updatedAt = root["updatedAt"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0,
                isDeleted = root["isDeleted"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                deletedAt = root["deletedAt"].nullLong(),
                excludeFromProfile = root["excludeFromProfile"]?.jsonPrimitive?.content?.toBoolean() ?: false,
            )
        } catch (_: Exception) {
            null
        }
    }

    /** 从分片字节里解析分片体。 */
    private fun parseShardBody(bytes: ByteArray): SyncShardProtocol.ShardBody? {
        return try {
            val root = Json.parseToJsonElement(String(bytes, Charsets.UTF_8)) as? JsonObject ?: return null
            val payload = root["payload"] ?: return null
            SyncShardProtocol.ShardBody(
                kind = root["kind"]?.jsonPrimitive?.content ?: return null,
                id = root["id"]?.jsonPrimitive?.content ?: return null,
                revision = root["revision"]?.jsonPrimitive?.content?.toLongOrNull() ?: return null,
                deletedAt = root["deletedAt"]?.let { if (it is JsonPrimitive && !it.jsonPrimitive.isString) it.jsonPrimitive.content.toLongOrNull() else null },
                originDevice = root["originDevice"]?.jsonPrimitive?.content ?: "",
                base = root["base"]?.jsonPrimitive?.content ?: "",
                payload = String(payload.toString().toByteArray(Charsets.UTF_8), Charsets.UTF_8).toByteArray(Charsets.UTF_8),
            )
        } catch (_: Exception) {
            null
        }
    }

    /**
     * 读可为空的字符串（JSON null 与缺字段都给 null）。
     *
     * 直接取 jsonPrimitive.content 会把 JsonNull 读成字面量 "null"。
     */
    private fun kotlinx.serialization.json.JsonElement?.nullString(): String? {
        if (this == null || this is kotlinx.serialization.json.JsonNull) return null
        val primitive = this as? JsonPrimitive ?: return null
        return primitive.content
    }

    /** 读可为空的数字（JSON null 与缺字段都给 null）。 */
    private fun kotlinx.serialization.json.JsonElement?.nullLong(): Long? {
        if (this == null || this is kotlinx.serialization.json.JsonNull) return null
        val primitive = this as? JsonPrimitive ?: return null
        return primitive.content.toLongOrNull()
    }

    /** 从分片名里取实体类型；解析不出来时用空串（排在有效分片后面）。 */
    private fun WebDavSyncAdapter.ObjectRef.kindOf(): String =
        SyncShardProtocol.parseShardName(name)?.kind ?: ""

    /** 从分片名里取实体 id；解析不出来时用空串。 */
    private fun WebDavSyncAdapter.ObjectRef.entityIdOf(): String =
        SyncShardProtocol.parseShardName(name)?.id ?: ""

    /** 从分片名里取修订号（数值）；解析不出来时按 0。 */
    private fun WebDavSyncAdapter.ObjectRef.revisionOf(): Long =
        SyncShardProtocol.parseShardName(name)?.revision ?: 0L

    /** 笔记 → 分片里的实体结构。字段与桌面 backupNote 对应。 */
    private fun NoteView.toShardEntity(): SyncShardProtocol.NoteEntity = SyncShardProtocol.NoteEntity(
        id = id,
        title = title,
        bodyMd = bodyMd,
        // notebook / archivedAt / sourceMaterialId 必须一起带：
        // payload 字节决定分片名，少了这三个字段两端就互相看不见对方的分片。
        notebook = notebook,
        tags = tags,
        isPinned = isPinned,
        isFavorite = isFavorite,
        archivedAt = archivedAt,
        sourceMaterialId = sourceMaterialId,
        currentRevision = currentRevision,
        createdAt = createdAt,
        updatedAt = updatedAt,
        isDeleted = isDeleted,
        deletedAt = deletedAt,
        excludeFromProfile = excludeFromProfile,
    )
}