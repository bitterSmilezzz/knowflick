package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import com.knowflick.app.domain.PracticeQuestion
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
    private val state: SyncStateSink,
    private val device: String,
    /** 落盘用；应用远端内容时写进本机的权威副本。 */
    private val storage: NoteStorage? = null,
    /** 冲突副本的落盘处；没有它时冲突只计数不留内容。 */
    private val conflictStore: SyncConflictSink? = null,
    /** 非空表示同步通道启用端到端加密（与桌面 ShardSealer 同容器格式）。 */
    passphrase: String = "",
    /** 扩展实体只读缓存；提供时题目/信息流收藏/目标/产物/碎片/转写会被保存供只读查看。 */
    private val extrasStore: SyncExtrasSink? = null,
) {
    private val sealer: SyncE2ee.Sealer? = if (passphrase.isNotEmpty()) SyncE2ee.Sealer(passphrase) else null
    private val decrypter: SyncE2ee.Decrypter? = if (passphrase.isNotEmpty()) SyncE2ee.Decrypter(passphrase) else null

    private fun uploadObject(ref: WebDavSyncAdapter.ObjectRef, bytes: ByteArray): Result<Unit> {
        val activeSealer = sealer ?: return adapter.upload(ref, bytes)
        val sealed = try {
            activeSealer.seal(bytes)
        } catch (error: Exception) {
            return Result.failure(IllegalStateException("加密同步分片失败：${error.message ?: "未知错误"}"))
        }
        return adapter.upload(ref, sealed)
    }

    private fun downloadObject(ref: WebDavSyncAdapter.ObjectRef): Result<ByteArray> {
        val downloaded = adapter.download(ref)
        if (downloaded.isFailure) return downloaded
        val raw = downloaded.getOrThrow()
        val activeDecrypter = decrypter ?: return Result.success(raw)
        // 与桌面 ShardSealer 同口径：非加密容器的旧明文分片透传（调用方不会静默丢数据）。
        if (!SyncE2ee.isEnvelope(raw)) return Result.success(raw)
        return try {
            Result.success(activeDecrypter.open(raw))
        } catch (_: Exception) {
            Result.failure(
                IllegalStateException("无法解密远端同步分片：口令可能与此前不一致，或该分片是用别的口令上传的"),
            )
        }
    }

    /** 一次推送的回执。 */
    data class PushResult(
        val uploaded: Int = 0,
        val skipped: Int = 0,
        val shards: List<String> = emptyList(),
        val batches: List<String> = emptyList(),
    )

    /** 一次拉取的回执。 */
    data class PullResult(
        val applied: Int = 0,
        val conflicts: Int = 0,
        val skipped: Int = 0,
        val shards: List<String> = emptyList(),
        val batches: Int = 0,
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
                uploadObject(WebDavSyncAdapter.ObjectRef(name), bytes)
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

    private data class PendingShard(
        val shardName: String,
        val kind: String,
        val id: String,
        val revision: Long,
        val payloadDigest: String,
    )

    /**
     * 同步协议 v2 推送（对齐桌面 `PushV2`）：把脏分片打成 `batch-<digest>.zip` 上传，
     * 并写入 `protocol-v2.json` 标记；批量对象名由分片集合确定，重试幂等。
     * 远端已有同名分片/批量包时跳过上传，但仍确认基线（与 v1 push 一致）。
     */
    fun pushV2(
        notes: List<NoteView>,
        now: Long = System.currentTimeMillis(),
        questions: List<PracticeQuestion> = emptyList(),
        attempts: List<PracticeStore.Attempt> = emptyList(),
    ): Result<PushResult> {
        val snapshot = state.load().getOrElse { return Result.failure(it) }
        val remote = adapter.list().getOrElse { return Result.failure(it) }
        val existing = remote.objects.map { it.name }.toMutableSet()
        if (!existing.contains(SyncBatchProtocol.PROTOCOL_V2_MARKER)) {
            uploadObject(
                WebDavSyncAdapter.ObjectRef(SyncBatchProtocol.PROTOCOL_V2_MARKER),
                SyncBatchProtocol.PROTOCOL_V2_CONTENT.toByteArray(Charsets.UTF_8),
            ).getOrElse { return Result.failure(it) }
            existing.add(SyncBatchProtocol.PROTOCOL_V2_MARKER)
        }
        var uploaded = 0
        var skipped = 0
        val shards = mutableListOf<String>()
        val batches = mutableListOf<String>()
        val pending = mutableListOf<SyncBatchProtocol.Entry>()
        val pendingMeta = mutableListOf<PendingShard>()
        var pendingBytes = 0
        fun flush(): Throwable? {
            if (pending.isEmpty()) return null
            val packed = try {
                SyncBatchProtocol.pack(pending, now)
            } catch (error: Exception) {
                return error
            }
            val batchName = SyncBatchProtocol.batchObjectName(pending)
            var batchUploaded = false
            if (!existing.contains(batchName)) {
                val upload = uploadObject(WebDavSyncAdapter.ObjectRef(batchName), packed.data)
                if (upload.isFailure) {
                    return upload.exceptionOrNull() ?: IllegalStateException("上传批量分片失败")
                }
                existing.add(batchName)
                batchUploaded = true
            }
            for (meta in pendingMeta) {
                state.acknowledge(
                    meta.kind, meta.id, meta.revision, meta.payloadDigest, SyncStateStore.TombstoneUpdate.KEEP,
                ).getOrElse { return it }
                uploaded++
                shards.add(meta.shardName)
            }
            if (batchUploaded) batches.add(batchName)
            pending.clear()
            pendingMeta.clear()
            pendingBytes = 0
            return null
        }
        // 入队一份分片：远端已有同名分片就只确认基线，否则攒进当前批量包。
        fun enqueue(kind: String, id: String, revision: Long, deletedAt: Long?, base: String, payload: ByteArray): Throwable? {
            val body = SyncShardProtocol.ShardBody(
                kind = kind,
                id = id,
                revision = revision,
                deletedAt = deletedAt,
                originDevice = device,
                base = base,
                payload = payload,
            )
            val bytes = SyncShardProtocol.encode(body)
            val name = SyncShardProtocol.shardName(body, bytes)
            val payloadDigest = SyncShardProtocol.digest(payload)
            if (existing.contains(name)) {
                skipped++
                return state.acknowledge(kind, id, revision, payloadDigest, SyncStateStore.TombstoneUpdate.KEEP)
                    .exceptionOrNull()
            }
            if (pending.size >= SyncBatchProtocol.MAX_ENTRIES ||
                (pendingBytes + bytes.size > SyncBatchProtocol.MAX_UNCOMPRESSED && pending.isNotEmpty())
            ) {
                flush()?.let { return it }
            }
            pending.add(SyncBatchProtocol.Entry(name, bytes))
            pendingMeta.add(PendingShard(name, kind, id, revision, payloadDigest))
            pendingBytes += bytes.size
            return null
        }
        for (note in notes) {
            val entity = snapshot.entities[SyncStateStore.keyOf("note", note.id)] ?: continue
            if (!entity.localDirty) {
                skipped++
                continue
            }
            val payload = SyncShardProtocol.encodeNote(note.toShardEntity())
            enqueue("note", note.id, entity.revision, entity.deletedAt, entity.baseFingerprint, payload)
                ?.let { return Result.failure(it) }
        }
        // 本机自建的题目也推给桌面：远端 id 带设备前缀，避免与桌面自己的题目 id 撞车。
        // 从桌面同步回来的题目（`sync-` 前缀）不推回去，否则会在桌面多出一份。
        for (question in questions) {
            if (question.id.startsWith(SYNCED_QUESTION_PREFIX)) continue
            // 设备标识为空时推出去的远端 id 无法在拉取时认出是本机的，会多出一份只读副本。
            if (device.isBlank()) continue
            val remoteId = remoteQuestionId(device, question.id)
            val entity = snapshot.entities[SyncStateStore.keyOf(SyncExtrasStore.KIND_QUESTION, remoteId)]
            if (entity != null && !entity.localDirty) {
                skipped++
                continue
            }
            val payload = SyncShardProtocol.encodeQuestion(question.toShardEntity(remoteId, now))
            enqueue(
                SyncExtrasStore.KIND_QUESTION,
                remoteId,
                entity?.revision ?: 1L,
                entity?.deletedAt,
                entity?.baseFingerprint ?: "",
                payload,
            )?.let { return Result.failure(it) }
        }
        // 本机作答也推给桌面（FR-SYN-04）：作答是不可变事件，远端 id 由「设备 + 题目 + 作答时间」稳定派生，
        // 重复推送算出同一个分片名，远端不会多出一份。题目必须在本机题库里（否则是悬空作答）。
        if (device.isNotBlank()) {
            val known = questions.map { it.id }.toSet()
            for (attempt in attempts) {
                if (attempt.questionId !in known) continue
                val remoteQuestionId = remoteQuestionIdFor(device, attempt.questionId)
                val remoteId = remoteAttemptId(device, attempt.questionId, attempt.answeredAt)
                val entity = snapshot.entities[SyncStateStore.keyOf(KIND_ATTEMPT, remoteId)]
                if (entity != null && !entity.localDirty) {
                    skipped++
                    continue
                }
                val payload = SyncShardProtocol.encodeAttempt(
                    SyncShardProtocol.AttemptEntity(
                        id = remoteId,
                        questionId = remoteQuestionId,
                        mode = "drill",
                        startedAt = attempt.answeredAt,
                        durationMs = 0,
                        responseJson = attempt.responseJson,
                        correct = attempt.correct,
                        createdAt = attempt.answeredAt,
                    ),
                )
                enqueue(
                    KIND_ATTEMPT,
                    remoteId,
                    entity?.revision ?: 1L,
                    entity?.deletedAt,
                    entity?.baseFingerprint ?: "",
                    payload,
                )?.let { return Result.failure(it) }
            }
        }
        flush()?.let { return Result.failure(it) }
        return Result.success(PushResult(uploaded, skipped, shards, batches))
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
        val byName = page.objects.associateBy { it.name }
        var skipped = 0
        // 同步 v2 批量包：先解包出内嵌分片（旧散装分片仍然兼容）。
        val batched = HashMap<String, ByteArray>()
        var batchCount = 0
        for (ref in page.objects) {
            if (!SyncBatchProtocol.isBatchName(ref.name)) continue
            val downloaded = downloadObject(ref)
            if (downloaded.isFailure) {
                val error = downloaded.exceptionOrNull()!!
                if (error is WebDavSyncAdapter.Companion.NotFoundException) {
                    skipped++
                    continue
                }
                return Result.failure(error)
            }
            val entries = try {
                SyncBatchProtocol.unpack(downloaded.getOrThrow())
            } catch (error: Exception) {
                return Result.failure(IllegalStateException("解包同步批量分片失败：${error.message ?: ref.name}"))
            }
            var added = false
            for (entry in entries) {
                if (SyncShardProtocol.parseShardName(entry.name) == null) {
                    return Result.failure(IllegalStateException("批量分片 ${ref.name} 包含无效条目 ${entry.name}"))
                }
                if (batched.containsKey(entry.name)) continue
                batched[entry.name] = entry.data
                added = true
            }
            if (added) batchCount++
        }
        // 顺序规则在 [ShardOrdering]（纯函数，由黄金向量钉住与桌面一致）。
        val ordered = ShardOrdering.order((page.objects.map { it.name } + batched.keys).distinct())
        var applied = 0
        // 回退点**懒写**：只有真的要覆盖本机笔记时才写。
        // 分片是内容寻址的、远端永不删除，若按「有对象就写」会在每次同步
        // （包括什么都没做的空闲拉取）都留一份，5 份轮转很快被耗尽——
        // 等真需要回退时，有用的那几份已经被挤掉了。
        var snapshotTaken = false
        fun ensureSnapshot() {
            if (snapshotTaken) return
            storage?.writeSyncSnapshot(now)
            snapshotTaken = true
        }
        var conflictCount = 0
        val shards = mutableListOf<String>()
        for (name in ordered) {
            val parsed = SyncShardProtocol.parseShardName(name)
            if (parsed == null) {
                skipped++
                continue
            }
            if (state.hasSeenShard(name).getOrElse { false }) {
                skipped++
                continue
            }
            val bytes: ByteArray
            val preloaded = batched[name]
            if (preloaded != null) {
                bytes = preloaded
            } else {
                val ref = byName[name]
                if (ref == null) {
                    skipped++
                    continue
                }
                // 列举与下载之间被删掉是正常竞态（跳过）；其它错误要报出来。
                val downloaded = downloadObject(ref)
                if (downloaded.isFailure) {
                    val error = downloaded.exceptionOrNull()!!
                    if (error is WebDavSyncAdapter.Companion.NotFoundException) {
                        skipped++
                        continue
                    }
                    return Result.failure(error)
                }
                bytes = downloaded.getOrThrow()
            }
            val body = parseShardBody(bytes)
            if (body == null) {
                // 解析不出来就跳过：远端可能有别的工具放的杂项文件，不该让它们改坏本机。
                skipped++
                continue
            }
            // 校验：内容与文件名必须一致。
            if (body.kind != parsed.kind || body.id.isEmpty() || body.revision != parsed.revision) {
                return Result.failure(IllegalStateException("同步分片 ${name} 的内容与文件名不一致"))
            }
            // 桌面同步 v2 还会推送题目/学习目标/信息流收藏/产物/碎片/转写等扩展实体；
            // 本端只把笔记写进权威库，扩展实体进入只读缓存（未提供缓存时安全跳过），
            // 绝不能把它们的 payload 当笔记写入。
            if (body.kind != "note") {
                if (body.kind == KIND_ATTEMPT && body.id.startsWith("android-$device-")) {
                    // 本端推上去的作答：只记回执（桌面侧负责落库），不进只读缓存。
                    state.rememberShard(name).getOrElse { return Result.failure(it) }
                    skipped++
                    continue
                }
                if (body.kind == SyncExtrasStore.KIND_QUESTION && isOwnRemoteQuestionId(body.id, device)) {
                    // 本端推上去的题目：只有「本端已对齐过这一版」才跳过；
                    // 桌面后来改过（修订更高或内容不同）时照常进只读缓存，不能把别端的改动悄悄丢掉。
                    val local = state.load().getOrElse { return Result.failure(it) }
                        .entities[SyncStateStore.keyOf(body.kind, body.id)]
                    val alreadyOurs = local != null && body.revision <= local.revision &&
                        (local.baseFingerprint.isEmpty() || local.baseFingerprint == SyncShardProtocol.digest(body.payload))
                    if (alreadyOurs) {
                        state.rememberShard(name).getOrElse { return Result.failure(it) }
                        skipped++
                        continue
                    }
                }
                if (extrasStore != null && SyncExtrasStore.isSupported(body.kind)) {
                    val saved = extrasStore.upsert(
                        kind = body.kind,
                        id = body.id,
                        rawJson = String(body.payload, Charsets.UTF_8),
                        revision = body.revision,
                        updatedAt = now,
                    )
                    if (saved.isFailure) {
                        return Result.failure(
                            IllegalStateException("保存远端扩展实体失败：${saved.exceptionOrNull()?.message ?: body.kind}"),
                        )
                    }
                    state.rememberShard(name).getOrElse { return Result.failure(it) }
                }
                skipped++
                continue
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
                        ensureSnapshot()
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
                                state.rememberShard(name).getOrElse { return Result.failure(it) }
                                continue
                            }
                            is NoteStorage.NoteSyncOutcome.Failed -> {
                                return Result.failure(IllegalStateException(outcome.message))
                            }
                        }
                    }
                    applied++
                    shards.add(name)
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
            state.rememberShard(name).getOrElse { return Result.failure(it) }
        }
        return Result.success(PullResult(applied, conflictCount, skipped, shards, batchCount))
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



    /** 笔记 → 分片里的实体结构。字段与桌面 backupNote 对应。 */
    private fun PracticeQuestion.toShardEntity(remoteId: String, now: Long): SyncShardProtocol.QuestionEntity =
        SyncShardProtocol.QuestionEntity(
            id = remoteId,
            type = type.wire,
            stem = stem,
            // 键必须与练习页的作答口径一致：练习页按**位置**给选项键（`optionKey(index)`），
            // 答案键也是位置键。按文本前缀拆键会让「B. 乙」排在第一位时推成 B，而本地判分按 A。
            options = options.mapIndexed { index, option ->
                ('A' + index).toString() to optionTextOnly(index, option)
            },
            answerKeys = answer.keys,
            answerBool = answer.bool,
            answerReference = answer.reference,
            sourceKind = "user",
            createdAt = now,
            updatedAt = now,
        )

    /** 去掉选项串开头与自己位置键相同的键前缀，避免桌面显示成「A. A. 甲」。 */
    private fun optionTextOnly(index: Int, raw: String): String {
        val key = ('A' + index).toString()
        val trimmed = raw.trim()
        for (separator in listOf(".", "、", ")", "）")) {
            if (trimmed.startsWith("$key$separator")) return trimmed.substring(key.length + 1).trim()
        }
        return trimmed
    }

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

    companion object {
        /** 从桌面同步回来、再导入本地题库的题目 id 前缀；这类题目不推回桌面。 */
        const val SYNCED_QUESTION_PREFIX = "sync-"

        /** 本机题目推送到桌面时使用的远端 id：带设备前缀，避免与桌面自己的题目 id 撞车。 */
        fun remoteQuestionId(device: String, localId: String): String = "android-$device-$localId"

        /** 作答分片的实体类型（与桌面 SyncKindAttempt 同名）。 */
        const val KIND_ATTEMPT = "question_attempt"

        /** 本机题目 id → 远端题目 id：从桌面同步回来的题目用桌面原 id，本机自建的带设备前缀。 */
        fun remoteQuestionIdFor(device: String, localQuestionId: String): String =
            if (localQuestionId.startsWith(SYNCED_QUESTION_PREFIX)) {
                localQuestionId.removePrefix(SYNCED_QUESTION_PREFIX)
            } else {
                remoteQuestionId(device, localQuestionId)
            }

        /** 本机作答 → 远端作答 id：由设备、题目与作答时间稳定派生（作答不可变，重推不产生新对象）。 */
        fun remoteAttemptId(device: String, localQuestionId: String, answeredAt: Long): String =
            "android-$device-$localQuestionId-$answeredAt"

        /** 远端 id 反解回本机题目 id；不是本机推上去的返回 null。 */
        fun localQuestionId(remoteId: String, device: String): String? {
            if (device.isBlank()) return null
            val prefix = "android-$device-"
            return if (remoteId.startsWith(prefix) && remoteId.length > prefix.length) {
                remoteId.substring(prefix.length)
            } else {
                null
            }
        }

        /** 远端分片是否由**本机**推上去的题目（拉回来时不再缓存成只读副本）。 */
        fun isOwnRemoteQuestionId(id: String, device: String): Boolean =
            device.isNotBlank() && id.startsWith("android-$device-")
    }
}