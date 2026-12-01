package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 处理一条同步冲突（P3-5.3），对应桌面 `ResolveSyncConflictWithBody`。
 *
 * 为什么不能只把冲突从列表里删掉：`keep_local` 恰好符合「本端本来就保留」的状态，
 * 看不出来；但 `keep_remote` 不把远端内容落进本端、`merged` 没有地方写合并结果，
 * 那样的「人工合并」是**假动作**——冲突从列表消失，用户以为处理完了，内容其实没变。
 * 桌面为这件事专门加过一个带 body 的重载（见其注释）。所以这里三种处理都要真的改内容：
 *  - [Resolution.KEEP_LOCAL]：什么都不写，只标记已处理（本端内容就是用户要的那份）；
 *  - [Resolution.KEEP_REMOTE]：用冲突里存的**整份分片**强制落库，并更新同步基线；
 *  - [Resolution.MERGED]：把用户合并后的标题与正文按**编辑**语义写入（推进修订号）。
 *
 * 顺序不能反：先落内容、再标记已处理。反过来的话中间崩掉会留下一份
 * 「已处理」但其实没处理的冲突——列表里再也看不到它。
 */
class SyncConflictResolver(
    private val conflicts: SyncConflictStore,
    private val storage: NoteStorage,
    private val state: SyncStateStore,
) {

    /** 三种处理方式。 */
    enum class Resolution {
        /** 保留本端内容。 */
        KEEP_LOCAL,

        /** 采用远端那一版。 */
        KEEP_REMOTE,

        /** 已人工合并：调用方必须给出合并后的标题或正文。 */
        MERGED,
    }

    /**
     * 处理一条冲突。返回 null 表示成功，否则是可展示的失败原因。
     *
     * [mergedTitle] / [mergedBody] 只在 [Resolution.MERGED] 时使用，且至少要给一个：
     * 只标记一句「已合并」而不给内容，就是上面说的假动作。
     */
    fun resolve(
        conflict: SyncConflictStore.Conflict,
        resolution: Resolution,
        mergedTitle: String? = null,
        mergedBody: String? = null,
        now: Long = System.currentTimeMillis(),
    ): String? {
        if (resolution == Resolution.MERGED && mergedTitle.isNullOrEmpty() && mergedBody.isNullOrEmpty()) {
            return "合并后的内容不能为空：请把两端并成一份后提交，而不是只标记已合并"
        }
        when (resolution) {
            Resolution.KEEP_LOCAL -> Unit
            Resolution.KEEP_REMOTE -> {
                val body = parseShardBody(conflict.remoteJson)
                    ?: return "冲突里存的远端内容解析失败，无法采用；请重新同步一次"
                val remoteNote = body.payload.toNoteView()
                    ?: return "冲突里的远端笔记解析失败，无法采用"
                storage.applySyncedNoteForce(remoteNote, now)?.let { return it }
                // 采纳远端之后本端就与那一版对齐了：不更新基线的话，
                // 下一次拉取会把同一份分片再当一次新改动（桌面同一处理）。
                state.acknowledge(
                    body.kind,
                    body.id,
                    body.revision,
                    SyncShardProtocol.digest(body.payload),
                    SyncStateStore.TombstoneUpdate.SET(body.deletedAt),
                ).exceptionOrNull()?.let { return "采用远端后更新同步基线失败：${it.message}" }
            }
            Resolution.MERGED -> {
                val current = storage.snapshot().notes.firstOrNull { it.id == conflict.id }
                    ?: return "这条笔记已不在本机，无法合并；请重新同步一次"
                // 合并结果按**用户编辑**语义落库：它是本端产生的新内容，必须推进修订号。
                // 不推进就会把合并结果写在旧版号上，历史里同一版号对应两份内容。
                val outcome = storage.applyEdit(
                    noteId = current.id,
                    baseRevision = current.currentRevision,
                    title = mergedTitle?.takeIf { it.isNotEmpty() } ?: current.title,
                    bodyMd = mergedBody?.takeIf { it.isNotEmpty() } ?: current.bodyMd,
                    now = now,
                )
                when (outcome) {
                    is com.knowflick.app.domain.NoteSaveOutcome.Saved -> {
                        // 合并结果是本端新内容，要标脏才会被推出去。
                        state.touch("note", current.id).exceptionOrNull()?.let {
                            return "已合并并落盘，但同步状态没写上：${it.message}"
                        }
                    }
                    is com.knowflick.app.domain.NoteSaveOutcome.Failed -> return outcome.message
                    is com.knowflick.app.domain.NoteSaveOutcome.Conflict ->
                        return "本机内容刚被别处改过（现在是修订 ${outcome.currentRevision}），请刷新后重新合并"
                    com.knowflick.app.domain.NoteSaveOutcome.Unchanged -> Unit
                    is com.knowflick.app.domain.NoteSaveOutcome.Missing ->
                        return "这条笔记已不在本机，无法合并"
                }
            }
        }
        // 内容落完之后才标记已处理。
        conflicts.resolve(conflict.kind, conflict.id).exceptionOrNull()?.let {
            return "内容已处理，但冲突记录没清掉：${it.message}"
        }
        return null
    }

    /**
     * 从冲突里存的整份分片字节解析出分片体。
     *
     * payload 必须**从原始字节里切出**，不能解析成 JsonObject 再 toString()：
     * 桌面编 payload 时把 `<` `>` `&` 转成 \u003c / \u003e / \u0026，
     * kotlinx 解析后再序列化会把它们还原成裸字符，字节一变指纹就变——
     * 「采用远端」之后本端基线就与桌面不同，下一轮拉取会重复处理同一份内容。
     */
    private fun parseShardBody(raw: String): SyncShardProtocol.ShardBody? {
        return try {
            val root = Json.parseToJsonElement(raw) as? JsonObject ?: return null
            val payloadBytes = SyncShardProtocol.extractPayloadBytes(raw.toByteArray(Charsets.UTF_8))
            if (payloadBytes.isEmpty()) return null
            SyncShardProtocol.ShardBody(
                kind = root["kind"]?.jsonPrimitive?.content ?: return null,
                id = root["id"]?.jsonPrimitive?.content ?: return null,
                revision = root["revision"]?.jsonPrimitive?.content?.toLongOrNull() ?: return null,
                deletedAt = root["deletedAt"].nullLong(),
                originDevice = root["originDevice"]?.jsonPrimitive?.content ?: "",
                base = root["base"]?.jsonPrimitive?.content ?: "",
                payload = payloadBytes,
            )
        } catch (_: Exception) {
            null
        }
    }

    private fun kotlinx.serialization.json.JsonElement?.nullLong(): Long? {
        if (this == null || this is kotlinx.serialization.json.JsonNull) return null
        val primitive = this as? JsonPrimitive ?: return null
        return primitive.content.toLongOrNull()
    }

    /** 把分片 payload 的字节解成本机笔记（与 SyncEngine 的解析同一口径）。 */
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

    private fun kotlinx.serialization.json.JsonElement?.nullString(): String? {
        if (this == null || this is kotlinx.serialization.json.JsonNull) return null
        val primitive = this as? JsonPrimitive ?: return null
        return primitive.content
    }
}
