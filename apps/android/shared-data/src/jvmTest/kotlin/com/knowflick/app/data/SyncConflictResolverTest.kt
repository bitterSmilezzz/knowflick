package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 冲突处理的三种方式（P3-5.3）。
 *
 * 重点不是「冲突记录消失了」，而是**内容真的变了**：
 * 只标记已处理、不落内容的「人工合并」是假动作——冲突从列表消失，
 * 用户以为处理完了，内容其实没动（桌面为这件事专门加过带 body 的重载）。
 */
class SyncConflictResolverTest {

    private val dir: File = File.createTempFile("conflict-resolver", "").apply { delete(); mkdirs() }
    private val storage = NoteStorage(dir)
    private val state = SyncStateStore(dir)
    private val conflicts = SyncConflictStore(dir)
    private val resolver = SyncConflictResolver(conflicts, storage, state)

    @AfterTest
    fun cleanup() {
        dir.deleteRecursively()
    }

    private fun localNote(title: String = "本地标题", body: String = "本地正文", revision: Long = 1) = NoteView(
        id = "n1", title = title, bodyMd = body,
        currentRevision = revision, createdAt = 50, updatedAt = 100,
    )

    /** 构造一条冲突记录：远端那份是「远端标题 / 远端正文」，修订号与本地相同。 */
    private fun seedConflict(remoteRevision: Long = 1): SyncConflictStore.Conflict {
        val body = SyncShardProtocol.ShardBody(
            kind = "note", id = "n1", revision = remoteRevision, deletedAt = null,
            originDevice = "device-a", base = "",
            payload = SyncShardProtocol.encodeNote(
                SyncShardProtocol.NoteEntity(
                    id = "n1", title = "远端标题", bodyMd = "远端正文", tags = emptyList(),
                    currentRevision = remoteRevision, createdAt = 50, updatedAt = 200,
                ),
            ),
        )
        val conflict = SyncConflictStore.Conflict(
            kind = "note", id = "n1",
            localJson = "",
            remoteJson = String(SyncShardProtocol.encode(body), Charsets.UTF_8),
            localRevision = 1, remoteRevision = remoteRevision, detectedAt = 500,
        )
        conflicts.record(conflict).getOrThrow()
        return conflict
    }

    /** 保留本端：内容一个字都不动，只把冲突标记处理完。 */
    @Test
    fun keepLocalLeavesContentUntouched() {
        storage.importNotes(listOf(localNote()), now = 1)
        val conflict = seedConflict()
        assertNull(resolver.resolve(conflict, SyncConflictResolver.Resolution.KEEP_LOCAL, now = 900))
        val local = storage.snapshot().notes.first { it.id == "n1" }
        assertEquals("本地标题", local.title, "保留本端不该改标题")
        assertEquals("本地正文", local.bodyMd, "保留本端不该改正文")
        assertEquals(0, conflicts.load().getOrThrow().size, "冲突记录要清掉")
    }

    /**
     * 采用远端：远端内容必须**真的落进本机**，并更新同步基线。
     *
     * 这条是本轮最该守住的：只删冲突记录而不落内容，用户会以为已经采纳了远端。
     */
    @Test
    fun keepRemoteWritesRemoteContentAndBaseline() {
        storage.importNotes(listOf(localNote()), now = 1)
        val conflict = seedConflict(remoteRevision = 2)
        assertNull(resolver.resolve(conflict, SyncConflictResolver.Resolution.KEEP_REMOTE, now = 900))
        val local = storage.snapshot().notes.first { it.id == "n1" }
        assertEquals("远端标题", local.title, "采用远端后标题必须变成远端那份")
        assertEquals("远端正文", local.bodyMd)
        assertEquals(2L, local.currentRevision)
        // 采纳之后本端与那一版对齐：不写基线的话下次拉取会再当一次新改动。
        val entity = state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals(2L, entity.syncedRevision, "要记已对齐版本")
        assertTrue(entity.baseFingerprint.isNotEmpty(), "要记基线")
        assertEquals(0, conflicts.load().getOrThrow().size)
    }

    /**
     * 采用远端后写的基线必须是**原始 payload 字节**的指纹。
     *
     * 冲突记录里存的是分片体原始字节；Go 编 payload 时把 `<` `>` `&` 转成
     * \u003c / \u003e / \u0026。若用 kotlinx 解析再 toString() 重序列化，
     * 这些转义会被还原成裸字符，指纹就与桌面算的不同——
     * 结果是「采纳了远端」之后本端基线对不上，下一轮拉取又把它当一次新改动。
     */
    @Test
    fun keepRemoteUsesOriginalPayloadBytesForBaseline() {
        storage.importNotes(listOf(localNote()), now = 1)
        val entity = SyncShardProtocol.NoteEntity(
            id = "n1", title = "a<b>&c", bodyMd = "正文", tags = emptyList(),
            currentRevision = 2, createdAt = 50, updatedAt = 200,
        )
        val originalPayload = SyncShardProtocol.encodeNote(entity)
        val body = SyncShardProtocol.ShardBody(
            kind = "note", id = "n1", revision = 2, deletedAt = null,
            originDevice = "device-a", base = "", payload = originalPayload,
        )
        val conflict = SyncConflictStore.Conflict(
            kind = "note", id = "n1",
            localJson = "",
            remoteJson = String(SyncShardProtocol.encode(body), Charsets.UTF_8),
            localRevision = 1, remoteRevision = 2, detectedAt = 500,
        )
        conflicts.record(conflict).getOrThrow()

        assertNull(resolver.resolve(conflict, SyncConflictResolver.Resolution.KEEP_REMOTE, now = 900))
        val stateEntity = state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals(
            SyncShardProtocol.digest(originalPayload),
            stateEntity.baseFingerprint,
            "基线必须是原始 payload 字节的指纹，不是重新序列化后的"
                + "（当前值 ${stateEntity.baseFingerprint.take(12)}）",
        )
    }

    /** 采用远端时不许把本端修订号改小。 */
    @Test
    fun keepRemoteNeverLowersRevision() {
        storage.importNotes(listOf(localNote(revision = 5)), now = 1)
        val conflict = seedConflict(remoteRevision = 2)
        assertNull(resolver.resolve(conflict, SyncConflictResolver.Resolution.KEEP_REMOTE, now = 900))
        val local = storage.snapshot().notes.first { it.id == "n1" }
        assertEquals("远端标题", local.title, "内容要换成远端的")
        assertEquals(5L, local.currentRevision, "修订号只增不减")
    }

    /**
     * 已人工合并：合并结果按**编辑**语义写入并推进修订号。
     *
     * 不推进就会把合并结果写在旧版号上，历史里同一版号对应两份内容。
     */
    @Test
    fun mergedWritesBodyAndAdvancesRevision() {
        storage.importNotes(listOf(localNote()), now = 1)
        val conflict = seedConflict(remoteRevision = 2)
        val error = resolver.resolve(
            conflict, SyncConflictResolver.Resolution.MERGED,
            mergedTitle = "合并后的标题", mergedBody = "合并后的正文", now = 900,
        )
        assertNull(error, "合并不该失败：$error")
        val local = storage.snapshot().notes.first { it.id == "n1" }
        assertEquals("合并后的标题", local.title)
        assertEquals("合并后的正文", local.bodyMd)
        assertEquals(2L, local.currentRevision, "合并是用户编辑，要推进修订号")
        // 合并结果是本端新内容，要标脏才会被推出去。
        val entity = state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertTrue(entity.localDirty, "合并结果要标脏")
        assertEquals(0, conflicts.load().getOrThrow().size)
    }

    /** 只标记「已合并」而不给内容就是假动作，必须拒绝。 */
    @Test
    fun mergedWithoutContentIsRejected() {
        storage.importNotes(listOf(localNote()), now = 1)
        val conflict = seedConflict()
        val error = resolver.resolve(conflict, SyncConflictResolver.Resolution.MERGED, now = 900)
        assertTrue(error != null, "不给合并内容必须拒绝")
        assertEquals(1, conflicts.load().getOrThrow().size, "拒绝时冲突要留着")
        val local = storage.snapshot().notes.first { it.id == "n1" }
        assertEquals("本地标题", local.title, "拒绝时内容不能变")
    }
}
