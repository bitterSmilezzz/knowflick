package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** 同步协议 v2：Android 批量推送/批量拉取与桌面契约对齐。 */
class SyncEngineV2Test {

    private fun tempDir(): File = File.createTempFile("sync-engine-v2", "").apply { delete(); mkdirs() }

    private fun note(id: String, title: String, body: String, revision: Long = 1): NoteView = NoteView(
        id = id,
        title = title,
        bodyMd = body,
        currentRevision = revision,
        updatedAt = 100,
        createdAt = 50,
    )

    @Test
    fun batchObjectNameMatchesDesktopFormula() {
        // 黄金向量：sha256("a:" + sha256("hello") + "\n" + "b:" + sha256("world") + "\n")
        val entries = listOf(
            SyncBatchProtocol.Entry("b", "world".toByteArray()),
            SyncBatchProtocol.Entry("a", "hello".toByteArray()),
        )
        val expected = "batch-56f86f23f5ac30a34dd971882fad9f699a61ffb12541a713d14486bbfcc38000.zip"
        assertEquals(expected, SyncBatchProtocol.batchObjectName(entries))
        assertTrue(SyncBatchProtocol.isBatchName(expected))
        assertFalse(SyncBatchProtocol.isBatchName("protocol-v2.json"))
        assertFalse(SyncBatchProtocol.isBatchName("batch-short.zip"))
        assertFalse(SyncBatchProtocol.isBatchName("batch-" + "g".repeat(64) + ".zip"))
    }

    @Test
    fun pushV2UploadsBatchAndMarkerThenPullApplies() {
        val server = MiniWebDavServer()
        try {
            val dirA = tempDir()
            val stateA = SyncStateStore(dirA)
            stateA.touch("note", "n1").getOrThrow()
            val adapterA = WebDavSyncAdapter(server.baseUrl, "u", "p")
            val engineA = SyncEngine(adapterA, stateA, "device-a")
            val pushed = engineA.pushV2(listOf(note("n1", "标题", "正文"))).getOrThrow()
            assertEquals(1, pushed.uploaded)
            assertEquals(1, pushed.batches.size)
            assertEquals(1, pushed.shards.size)
            assertTrue(pushed.shards.single().startsWith("note-n1-r1."))
            val names = server.objectNames()
            assertTrue("应写入协议标记：$names", names.contains(SyncBatchProtocol.PROTOCOL_V2_MARKER))
            assertTrue("应上传批量包：$names", SyncBatchProtocol.isBatchName(pushed.batches.single()))
            assertFalse("v2 不再上传散装分片：$names", names.contains(pushed.shards.single()))
            val entity = stateA.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertFalse(entity.localDirty)
            assertTrue(entity.baseFingerprint.isNotEmpty())

            // 重试：同名批量包已在远端，不再上传也不再新增对象。
            val again = engineA.pushV2(listOf(note("n1", "标题", "正文"))).getOrThrow()
            assertEquals(0, again.uploaded)
            assertEquals(0, again.batches.size)
            assertEquals(names, server.objectNames())

            // 另一台设备拉取批量包并应用。
            val stateB = SyncStateStore(tempDir())
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b")
            val pulled = engineB.pull(emptyList()).getOrThrow()
            assertEquals(1, pulled.applied)
            assertEquals(0, pulled.conflicts)
            assertEquals(1, pulled.batches)
            assertEquals(1, pulled.shards.size)
            val acked = stateB.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertEquals(1L, acked.syncedRevision)

            // 重放：批量包内分片已记回执，不再重复应用。
            val replay = engineB.pull(emptyList()).getOrThrow()
            assertEquals(0, replay.applied)
            assertTrue(replay.skipped >= 1)
        } finally {
            server.stop()
        }
    }

    @Test
    fun pullReadsBatchWithoutScatteredShards() {
        val server = MiniWebDavServer()
        try {
            val payload = SyncShardProtocol.encodeNote(
                SyncShardProtocol.NoteEntity(
                    id = "n2",
                    title = "远端批量笔记",
                    bodyMd = "批量正文",
                    currentRevision = 1,
                    createdAt = 10,
                    updatedAt = 20,
                ),
            )
            val body = SyncShardProtocol.ShardBody(
                kind = "note",
                id = "n2",
                revision = 1,
                deletedAt = null,
                originDevice = "device-a",
                base = "",
                payload = payload,
            )
            val bytes = SyncShardProtocol.encode(body)
            val shardName = SyncShardProtocol.shardName(body, bytes)
            val entries = listOf(SyncBatchProtocol.Entry(shardName, bytes))
            val packed = SyncBatchProtocol.pack(entries, 123L)
            val adapter = WebDavSyncAdapter(server.baseUrl, "u", "p")
            adapter.upload(
                WebDavSyncAdapter.ObjectRef(SyncBatchProtocol.batchObjectName(entries)),
                packed.data,
            ).getOrThrow()
            server.putObject("notes.txt", "ignored".toByteArray())

            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(adapter, state, "device-b")
            val result = engine.pull(emptyList()).getOrThrow()
            assertEquals(1, result.applied)
            assertEquals(1, result.batches)
            assertEquals(listOf(shardName), result.shards)
            assertEquals(1L, state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n2")).syncedRevision)
        } finally {
            server.stop()
        }
    }

    @Test
    fun corruptOrInvalidBatchFailsPull() {
        val server = MiniWebDavServer()
        try {
            val adapter = WebDavSyncAdapter(server.baseUrl, "u", "p")
            val bogus = "batch-" + "a".repeat(64) + ".zip"
            adapter.upload(WebDavSyncAdapter.ObjectRef(bogus), "not a zip".toByteArray()).getOrThrow()
            val engine = SyncEngine(adapter, SyncStateStore(tempDir()), "device-b")
            val corrupt = engine.pull(emptyList())
            assertTrue(corrupt.isFailure)
            assertTrue(
                corrupt.exceptionOrNull()?.message.orEmpty().contains("解包同步批量分片失败"),
            )

            // 批量包结构合法但条目不是分片名 → 明确失败，不静默跳过。
            val entries = listOf(SyncBatchProtocol.Entry("not-a-shard", "x".toByteArray()))
            val packed = SyncBatchProtocol.pack(entries, 1L)
            val invalidName = SyncBatchProtocol.batchObjectName(entries)
            adapter.upload(WebDavSyncAdapter.ObjectRef(invalidName), packed.data).getOrThrow()
            val invalid = engine.pull(emptyList())
            assertTrue(invalid.isFailure)
            assertTrue(invalid.exceptionOrNull()?.message.orEmpty().contains("包含无效条目"))
        } finally {
            server.stop()
        }
    }

    @Test
    fun e2eeSealsMarkerAndBatchAndWrongPassphraseFails() {
        val server = MiniWebDavServer()
        try {
            val adapterA = WebDavSyncAdapter(server.baseUrl, "u", "p")
            val stateA = SyncStateStore(tempDir())
            stateA.touch("note", "n1").getOrThrow()
            val engineA = SyncEngine(adapterA, stateA, "device-a", passphrase = "同步口令")
            val pushed = engineA.pushV2(listOf(note("n1", "密文标题", "密文正文"))).getOrThrow()
            assertEquals(1, pushed.uploaded)
            val names = server.objectNames()
            assertTrue(names.contains(SyncBatchProtocol.PROTOCOL_V2_MARKER))
            for (name in names) {
                val bytes = server.objectBytes(name)!!
                assertTrue("远端对象必须为 KFENC 容器：$name", SyncE2ee.isEnvelope(bytes))
                assertFalse("远端不应出现明文 zip 头", bytes.size >= 2 && bytes[0] == 0x50.toByte() && bytes[1] == 0x4b.toByte())
            }

            val stateB = SyncStateStore(tempDir())
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b", passphrase = "同步口令")
            val pulled = engineB.pull(emptyList()).getOrThrow()
            assertEquals(1, pulled.applied)
            assertEquals(1, pulled.batches)

            val wrongEngine = SyncEngine(
                WebDavSyncAdapter(server.baseUrl, "u", "p"), SyncStateStore(tempDir()), "device-c", passphrase = "错误口令",
            )
            val failed = wrongEngine.pull(emptyList())
            assertTrue(failed.isFailure)
            assertTrue(failed.exceptionOrNull()?.message.orEmpty().contains("无法解密远端同步分片"))
        } finally {
            server.stop()
        }
    }

    @Test
    fun e2eePullStillAcceptsLegacyPlaintextShards() {
        val server = MiniWebDavServer()
        try {
            // 旧客户端上传明文散装分片；开启口令的新客户端仍应能拉取（透传而非整次失败）。
            val plainState = SyncStateStore(tempDir())
            plainState.touch("note", "legacy").getOrThrow()
            val plainEngine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), plainState, "device-a")
            plainEngine.pushV2(listOf(note("legacy", "旧明文", "正文"))).getOrThrow()

            val encryptedEngine = SyncEngine(
                WebDavSyncAdapter(server.baseUrl, "u", "p"), SyncStateStore(tempDir()), "device-b", passphrase = "新口令",
            )
            val pulled = encryptedEngine.pull(emptyList()).getOrThrow()
            assertEquals(1, pulled.applied)
        } finally {
            server.stop()
        }
    }

    @Test
    fun pullSkipsExtendedDesktopEntitiesWithoutPollutingNotes() {
        val server = MiniWebDavServer()
        try {
            val payload = SyncShardProtocol.encodeNote(
                SyncShardProtocol.NoteEntity(
                    id = "note-1", title = "正常笔记", bodyMd = "正文", currentRevision = 1, createdAt = 10, updatedAt = 20,
                ),
            )
            val noteBody = SyncShardProtocol.ShardBody(
                kind = "note", id = "note-1", revision = 1, deletedAt = null, originDevice = "desktop", base = "", payload = payload,
            )
            val noteBytes = SyncShardProtocol.encode(noteBody)
            val noteName = SyncShardProtocol.shardName(noteBody, noteBytes)
            // 题目扩展实体：payload 里带 id 但没有 title/body，若被当笔记解析会插入空笔记。
            val questionPayload = "{\"id\":\"q-1\",\"type\":\"judge\",\"stem\":\"题干\",\"answer\":{\"bool\":true}}".toByteArray()
            val questionBody = SyncShardProtocol.ShardBody(
                kind = "question", id = "q-1", revision = 1, deletedAt = null,
                originDevice = "desktop", base = "", payload = questionPayload,
            )
            val questionBytes = SyncShardProtocol.encode(questionBody)
            val questionName = SyncShardProtocol.shardName(questionBody, questionBytes)
            val entries = listOf(
                SyncBatchProtocol.Entry(noteName, noteBytes),
                SyncBatchProtocol.Entry(questionName, questionBytes),
            )
            val packed = SyncBatchProtocol.pack(entries, 100L)
            val adapter = WebDavSyncAdapter(server.baseUrl, "u", "p")
            adapter.upload(
                WebDavSyncAdapter.ObjectRef(SyncBatchProtocol.batchObjectName(entries)),
                packed.data,
            ).getOrThrow()

            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(adapter, state, "android")
            val result = engine.pull(emptyList()).getOrThrow()
            assertEquals(1, result.applied)
            assertEquals(listOf(noteName), result.shards)
            assertTrue(result.skipped >= 1)
            // 非 note 分片不应被记为已处理，未来支持扩展实体后还能重新拉取。
            assertFalse(state.hasSeenShard(questionName).getOrThrow())
            assertEquals(1L, state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "note-1")).syncedRevision)
        } finally {
            server.stop()
        }
    }

    @Test
    fun pullCachesExtendedEntitiesWhenExtrasStoreProvided() {
        val server = MiniWebDavServer()
        try {
            val payload = SyncShardProtocol.encodeNote(
                SyncShardProtocol.NoteEntity(
                    id = "note-1", title = "正常笔记", bodyMd = "正文", currentRevision = 1, createdAt = 10, updatedAt = 20,
                ),
            )
            val noteBody = SyncShardProtocol.ShardBody(
                kind = "note", id = "note-1", revision = 1, deletedAt = null, originDevice = "desktop", base = "", payload = payload,
            )
            val noteBytes = SyncShardProtocol.encode(noteBody)
            val noteName = SyncShardProtocol.shardName(noteBody, noteBytes)
            val questionPayload = "{\"id\":\"q-1\",\"type\":\"judge\",\"stem\":\"判断题干\",\"answer\":{\"bool\":true}}".toByteArray()
            val questionBody = SyncShardProtocol.ShardBody(
                kind = "question", id = "q-1", revision = 1, deletedAt = null,
                originDevice = "desktop", base = "", payload = questionPayload,
            )
            val questionBytes = SyncShardProtocol.encode(questionBody)
            val questionName = SyncShardProtocol.shardName(questionBody, questionBytes)
            val feedPayload = "{\"id\":\"f-1\",\"title\":\"收藏条目\",\"summary\":\"摘要\",\"sourceTitle\":\"来源\"}".toByteArray()
            val feedBody = SyncShardProtocol.ShardBody(
                kind = "feedsaved", id = "f-1", revision = 1, deletedAt = null,
                originDevice = "desktop", base = "", payload = feedPayload,
            )
            val feedBytes = SyncShardProtocol.encode(feedBody)
            val feedName = SyncShardProtocol.shardName(feedBody, feedBytes)
            val entries = listOf(
                SyncBatchProtocol.Entry(noteName, noteBytes),
                SyncBatchProtocol.Entry(questionName, questionBytes),
                SyncBatchProtocol.Entry(feedName, feedBytes),
            )
            val packed = SyncBatchProtocol.pack(entries, 100L)
            val adapter = WebDavSyncAdapter(server.baseUrl, "u", "p")
            adapter.upload(
                WebDavSyncAdapter.ObjectRef(SyncBatchProtocol.batchObjectName(entries)),
                packed.data,
            ).getOrThrow()

            val state = SyncStateStore(tempDir())
            val extras = SyncExtrasStore(tempDir())
            val engine = SyncEngine(adapter, state, "android", extrasStore = extras)
            val result = engine.pull(emptyList()).getOrThrow()
            assertEquals(1, result.applied)
            assertEquals(listOf(noteName), result.shards)
            val items = extras.load().getOrThrow()
            assertEquals(2, items.size)
            assertEquals("判断题干", items.first { it.kind == SyncExtrasStore.KIND_QUESTION }.title)
            assertEquals("收藏条目", items.first { it.kind == SyncExtrasStore.KIND_FEED_SAVED }.title)
            assertTrue(state.hasSeenShard(questionName).getOrThrow())
            // 重放不再重复写入。
            val caught = extras.load().getOrThrow().associate { it.kind + "/" + it.id to it.revision }
            val replay = engine.pull(emptyList()).getOrThrow()
            assertEquals(0, replay.applied)
            assertEquals(caught, extras.load().getOrThrow().associate { it.kind + "/" + it.id to it.revision })
        } finally {
            server.stop()
        }
    }
}
