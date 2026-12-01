package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * 同步编排的端到端测试：真实 HTTP 往返（本地最小 WebDAV 服务端）。
 *
 * 用真服务端而不是假适配器：请求体写错时假服务端照样绿——
 * 桌面在 PROPFIND body 上踩过这个坑，真实服务端直接回 400。
 */
class SyncEngineTest {

    private fun tempDir(): File = File.createTempFile("sync-engine", "").apply { delete(); mkdirs() }

    private fun note(id: String, title: String, body: String, revision: Long = 1, deleted: Boolean = false): NoteView = NoteView(
        id = id,
        title = title,
        bodyMd = body,
        currentRevision = revision,
        updatedAt = 100,
        createdAt = 50,
        isDeleted = deleted,
    )

    @Test
    fun pushUploadsShardAndClearsDirty() {
        val server = MiniWebDavServer()
        try {
            val dir = tempDir()
            val state = SyncStateStore(dir)
            state.touch("note", "n1").getOrThrow()
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-a")

            val result = engine.push(listOf(note("n1", "标题", "正文"))).getOrThrow()
            assertEquals("应上传一份", 1, result.uploaded)
            assertEquals(1, server.objectNames().size)
            val name = server.objectNames().first()
            assertTrue("分片名应带 kind 与修订号：$name", name.startsWith("note-n1-r1."))

            // 确认推送后必须清脏，否则这个改动会被反复推。
            val entity = state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertTrue("推送后不该再是脏的", !entity.localDirty)
            assertTrue("推送后必须记基线", entity.baseFingerprint.isNotEmpty())

            // 再推一次：同名分片已在远端，应跳过而不是重复上传。
            val again = engine.push(listOf(note("n1", "标题", "正文"))).getOrThrow()
            assertEquals("同名分片不该重复上传", 0, again.uploaded)
            assertEquals(1, server.objectNames().size)
        } finally {
            server.stop()
        }
    }

    // 不脏的实体不推：同步传变化，不是传全量。
    @Test
    fun pushSkipsCleanEntities() {
        val server = MiniWebDavServer()
        try {
            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-a")
            val result = engine.push(listOf(note("n1", "标题", "正文"))).getOrThrow()
            assertEquals("本机没改过就不该推", 0, result.uploaded)
            assertEquals(0, server.objectNames().size)
        } finally {
            server.stop()
        }
    }

    @Test
    fun pullAppliesRemoteShard() {
        val server = MiniWebDavServer()
        try {
            val dir = tempDir()
            val state = SyncStateStore(dir)
            // 远端有一份分片：安卓推的格式，桌面能认。
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b")
            val pushed = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()
            assertEquals(1, pushed.uploaded)

            val pull = engine.pull(emptyList()).getOrThrow()
            assertEquals("远端这份应被应用", 1, pull.applied)
            assertEquals(0, pull.conflicts)
            assertEquals(1, pull.shards.size)

            // 应用后必须记回执：同一份再拉一次要安静跳过。
            val again = engine.pull(emptyList()).getOrThrow()
            assertEquals("重放不该再应用", 0, again.applied)
            assertEquals(1, again.skipped)
        } finally {
            server.stop()
        }
    }

    // 本机有独立改动、基线又不吻合时，不能静默覆盖——要记冲突。
    @Test
    fun pullRecordsConflictWhenBaselineDiffers() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val state = SyncStateStore(tempDir())
            state.touch("note", "n1").getOrThrow()
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b")
            val pull = engine.pull(listOf(note("n1", "本地标题", "本地正文"))).getOrThrow()
            assertEquals("基线不符应记冲突", 1, pull.conflicts)
            assertEquals("冲突时不该应用", 0, pull.applied)
        } finally {
            server.stop()
        }
    }

    // PROPFIND 请求体必须是合法 XML：桌面踩过少一个尖括号的坑。
    @Test
    fun propfindRequestBodyIsWellFormed() {
        val server = MiniWebDavServer()
        try {
            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-a")
            engine.pull(emptyList()).getOrThrow()
            assertTrue("PROPFIND 请求体不能为空", server.lastPropfindBody.isNotEmpty())
            assertTrue("PROPFIND 请求体必须完整闭合", server.lastPropfindBody.trimEnd().endsWith("</propfind>"))
            assertTrue("PROPFIND 请求体必须自闭合 getcontentlength", server.lastPropfindBody.contains("<getcontentlength/>"))
        } finally {
            server.stop()
        }
    }

    // 判据说「应用」就得真的写进本机的权威副本：
    // 只更新同步状态而没落盘，等于用户那边什么也没变——回执却会说「已应用」。
    @Test
    fun pullWritesRemoteContentIntoLocalNotes() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val dir = tempDir()
            val storage = NoteStorage(dir)
            val state = SyncStateStore(dir)
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", storage)
            val pull = engine.pull(emptyList()).getOrThrow()
            assertEquals(1, pull.applied)

            val local = storage.snapshot()
            assertTrue("读取本机笔记不该失败", local.error == null)
            val applied = local.notes.firstOrNull { it.id == "n1" }
            assertNotNull("远端那篇必须真的落进本机笔记", applied)
            assertEquals("远端标题", applied!!.title)
            assertEquals("远端正文", applied.bodyMd)
            assertTrue("历史里也要留这一版", local.revisions.any { it.noteId == "n1" })
        } finally {
            server.stop()
        }
    }

    /**
     * 生产路径必须把**全部**字段编进 payload。
     *
     * toShardEntity 原先漏掉 notebook / archivedAt / sourceMaterialId，
     * 而这三个字段进 payload 字节、进而进分片名：真实笔记一旦带笔记本，
     * 两端算出不同名字，同一篇笔记在两台机器上互相看不见。
     *
     * 期望值取自桌面黄金向量（同一串字段由 Go json.Marshal 产出），
     * 所以这是「生产路径 → 桌面字节」的闭环，不是自己跟自己比。
     */
    @Test
    fun pushEncodesEveryFieldDesktopEncodes() {
        val server = MiniWebDavServer()
        try {
            val vectorText = javaClass.getResource("/sync-shard-vectors.json")!!.readText()
            val vector = SyncShardProtocol.parseNoteVectors(vectorText)
                .first { it.name == "带笔记本与归档的笔记" }
            val entity = vector.entity
            val view = NoteView(
                id = entity.id,
                title = entity.title,
                bodyMd = entity.bodyMd,
                notebook = entity.notebook,
                tags = entity.tags,
                isPinned = entity.isPinned,
                isFavorite = entity.isFavorite,
                archivedAt = entity.archivedAt,
                sourceMaterialId = entity.sourceMaterialId,
                currentRevision = entity.currentRevision,
                createdAt = entity.createdAt,
                updatedAt = entity.updatedAt,
            )
            val state = SyncStateStore(tempDir())
            state.touch("note", entity.id).getOrThrow()
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-a")
            engine.push(listOf(view)).getOrThrow()

            val uploaded = server.objectBytes(server.objectNames().first())!!
            val payload = SyncShardProtocol.extractPayloadBytes(uploaded)
            assertEquals(
                "推出的 payload 必须与桌面逐字节相同（少一个字段就会分片名不同）",
                String(vector.expectedPayload, Charsets.UTF_8),
                String(payload, Charsets.UTF_8),
            )
        } finally {
            server.stop()
        }
    }

    // 鉴权头缺失时服务端要拒：说明安卓确实带上了 Basic 鉴权。
    @Test
    fun basicAuthIsSent() {
        val server = MiniWebDavServer()
        try {
            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-a")
            val result = engine.pull(emptyList())
            assertTrue("带鉴权时不该失败", result.isSuccess)
        } finally {
            server.stop()
        }
    }
}