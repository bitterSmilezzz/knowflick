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

    /**
     * 拉到远端内容后必须写回同步基线与已对齐版本。
     *
     * 不写的后果：本端仍算「脏的」，下一轮又把同一份内容判一次；
     * 而且基线为空时判据第 1 步（「与上次共同内容一致，本端已越过这一版」）
     * 永远不会触发——远端发一份旧版本过来，本机就会把它当成新改动应用上去。
     */
    @Test
    fun pullRecordsBaselineAfterApplying() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val state = SyncStateStore(tempDir())
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b")
            engine.pull(emptyList()).getOrThrow()

            val entity = state.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertEquals("已对齐版本要记下来", 1L, entity.syncedRevision)
            assertTrue("基线要记下来，否则认不出已越过的版本", entity.baseFingerprint.isNotEmpty())
            assertTrue("应用远端内容后本端不该再是脏的", !entity.localDirty)
        } finally {
            server.stop()
        }
    }

    /**
     * 冲突不能把整批拉取中断。
     *
     * 早先一篇冲突笔记会让 [com.knowflick.app.data.SyncEngine.pull] 整条返回失败，
     * 同一批里其它笔记的改动全丢了——用户看到的是「同步失败」，却不知道自己丢了什么。
     */
    @Test
    fun conflictDoesNotAbortTheWholeBatch() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            source.touch("note", "n2").getOrThrow()
            val remote = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
            remote.push(listOf(note("n1", "远端标题", "远端正文"), note("n2", "远端标题二", "远端正文二")))
                .getOrThrow()

            val state = SyncStateStore(tempDir())
            // n1 本机有独立改动 → 冲突；n2 本机没有 → 正常应用。
            state.touch("note", "n1").getOrThrow()
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b")
            val pull = engine.pull(listOf(note("n1", "本地标题", "本地正文")))
            assertTrue("不该整批失败：${pull.exceptionOrNull()?.message}", pull.isSuccess)
            assertEquals(1, pull.getOrThrow().conflicts)
            // n2 本机没有 → 正常应用；冲突的 n1 不算进去。
            assertEquals("冲突的那篇不该被应用，其余的照常应用", 1, pull.getOrThrow().applied)
        } finally {
            server.stop()
        }
    }

    /**
     * 判据说「应用」、但写入时才发现同修订号内容不同——这条路也不能中断整批。
     *
     * 与上一条的区别在**冲突从哪冒出来**：那条是判据第 4 步就判成冲突，
     * 这条是判据放行、写库时才发现「同一修订号在库里已有不同内容」
     * （桌面那边叫 errShardHistoryDiverged）。
     *
     * 场景是两端各自从同一基线改到同一修订号：判据看到「基线吻合」判为应用，
     * 写库时才发现同版号内容不一样。
     *
     * 这条用例是补出来的：把冲突还原成「整批失败」时上一条**照样绿**，
     * 因为它根本没走到写入那一步——不补就等于这道分支没有守卫。
     */
    @Test
    fun sameRevisionDivergenceDoesNotAbortTheBatch() {
        val server = MiniWebDavServer()
        try {
            val dir = tempDir()
            val storage = NoteStorage(dir)
            // 本机已有 n1 的第 2 版（内容 X）。
            storage.importNotes(listOf(note("n1", "本地标题", "本地正文", revision = 2)), now = 1)
            val localNote = storage.snapshot().notes.first { it.id == "n1" }
            val localPayload = SyncShardProtocol.encodeNote(
                SyncShardProtocol.NoteEntity(
                    id = "n1", title = localNote.title, bodyMd = localNote.bodyMd,
                    tags = emptyList(), currentRevision = localNote.currentRevision,
                    createdAt = localNote.createdAt, updatedAt = localNote.updatedAt,
                ),
            )

            // 远端那份是**同一基线改到同一修订号**的另一份内容（Y）。
            val remoteBody = SyncShardProtocol.ShardBody(
                kind = "note", id = "n1", revision = 2, deletedAt = null,
                originDevice = "device-a", base = SyncShardProtocol.digest(localPayload),
                payload = SyncShardProtocol.encodeNote(
                    SyncShardProtocol.NoteEntity(
                        id = "n1", title = "远端标题", bodyMd = "远端正文",
                        tags = emptyList(), currentRevision = 2,
                        createdAt = 50, updatedAt = 100,
                    ),
                ),
            )
            val bytes = SyncShardProtocol.encode(remoteBody)
            server.putObject(SyncShardProtocol.shardName(remoteBody, bytes), bytes)

            val state = SyncStateStore(dir)
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", storage)
            val pull = engine.pull(listOf(localNote))
            assertTrue("不该整批失败：${pull.exceptionOrNull()?.message}", pull.isSuccess)
            assertEquals("同修订号内容不同要记成冲突", 1, pull.getOrThrow().conflicts)
            assertEquals("冲突的那篇不该被写进去", 0, pull.getOrThrow().applied)
            // 本地内容必须原样保留：静默选边是规格禁止的。
            val local = storage.snapshot().notes.first { it.id == "n1" }
            assertEquals("本地标题", local.title)
            assertEquals("本地正文", local.bodyMd)
        } finally {
            server.stop()
        }
    }

    /**
     * 冲突必须**留住远端那份内容**。
     *
     * 只加计数的话，那份内容就没人要了：表现是「同步说成功，另一台的改动悄悄没了」，
     * 正是规格里明令禁止的「静默选一边」。
     */
    @Test
    fun conflictKeepsRemoteContentOnDisk() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val state = SyncStateStore(tempDir())
            state.touch("note", "n1").getOrThrow()
            val store = SyncConflictStore(tempDir())
            val engine = SyncEngine(
                WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", null, store,
            )
            engine.pull(listOf(note("n1", "本地标题", "本地正文"))).getOrThrow()

            val conflicts = store.load().getOrThrow()
            assertEquals("冲突要留一条", 1, conflicts.size)
            assertEquals("note", conflicts[0].kind)
            assertEquals("n1", conflicts[0].id)
            assertTrue(
                "远端那份内容必须留在冲突记录里",
                conflicts[0].remoteJson.contains("远端标题"),
            )
            // 两份内容的可展示文本也要在记录时算好：
            // 界面只读字符串，不自己去解 JSON。
            assertEquals("本地标题", conflicts[0].localTitle)
            assertEquals("本地正文", conflicts[0].localPreview)
            assertEquals("远端标题", conflicts[0].remoteTitle)
            assertEquals("远端正文", conflicts[0].remoteBody)
            assertEquals("远端正文", conflicts[0].remotePreview)
        } finally {
            server.stop()
        }
    }

    /**
     * 墓碑必须真的传到另一台：A 删掉并同步，B 同步后这篇进回收站。
     *
     * 用产品真实入口（[NoteStorage.deleteNote]）而不是手动改 isDeleted：
     * 手动改等于绕过被测行为，测不出「删除这条路径上墓碑有没有被写」。
     */
    @Test
    fun tombstoneTravelsToTheOtherEnd() {
        val server = MiniWebDavServer()
        try {
            // A 端：先有这篇笔记，删掉，推送。
            val dirA = tempDir()
            val storageA = NoteStorage(dirA)
            storageA.importNotes(listOf(note("n1", "标题", "正文")), now = 1)
            val stateA = SyncStateStore(dirA)
            stateA.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(200)).getOrThrow()
            storageA.deleteNote("n1", now = 200).let { assertEquals(null, it) }
            val engineA = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateA, "device-a", storageA)
            val push = engineA.push(storageA.snapshot().notes).getOrThrow()
            assertEquals("删除态也要推出去", 1, push.uploaded)

            // B 端：同步，这篇必须进回收站（isDeleted=true）。
            val dirB = tempDir()
            val storageB = NoteStorage(dirB)
            val stateB = SyncStateStore(dirB)
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b", storageB)
            val pull = engineB.pull(emptyList()).getOrThrow()
            assertEquals(1, pull.applied)
            val remote = storageB.snapshot().notes.first { it.id == "n1" }
            assertTrue("远端删了，本机也该进回收站", remote.isDeleted)
            assertEquals("删除时间要一起带过来", 200L, remote.deletedAt)
            // 同步状态里的墓碑也要落，否则下次拉取认不出这篇已删。
            val entity = stateB.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertEquals("墓碑要写进同步状态", 200L, entity.deletedAt)
        } finally {
            server.stop()
        }
    }

    /**
     * 删除后从另一端拉回同一篇，本机不能复活。
     *
     * 这条是墓碑存在的**理由**：没有墓碑的话，A 删了、B 还留着旧版本，
     * B 会把「没有」当成「新增」再传回来，删除在两台机器上都生效不了。
     */
    @Test
    fun tombstoneSuppressesResurrection() {
        val server = MiniWebDavServer()
        try {
            val dirA = tempDir()
            val storageA = NoteStorage(dirA)
            storageA.importNotes(listOf(note("n1", "标题", "正文")), now = 1)
            val stateA = SyncStateStore(dirA)
            stateA.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(200)).getOrThrow()
            storageA.deleteNote("n1", now = 200).let { assertEquals(null, it) }
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateA, "device-a", storageA)
                .push(storageA.snapshot().notes).getOrThrow()

            // B 端已经拉过一次墓碑；再拉一次不该把这篇「复活」回来。
            val dirB = tempDir()
            val storageB = NoteStorage(dirB)
            val stateB = SyncStateStore(dirB)
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b", storageB)
            engineB.pull(emptyList()).getOrThrow()
            val afterFirst = storageB.snapshot().notes.firstOrNull { it.id == "n1" }
            assertTrue("第一次拉取后这篇是删除态", afterFirst!!.isDeleted)

            // 再拉一次：同样的分片应该被回执跳过，不该改状态。
            val second = engineB.pull(emptyList()).getOrThrow()
            assertEquals("重放不该再应用", 0, second.applied)
            val afterSecond = storageB.snapshot().notes.first { it.id == "n1" }
            assertTrue("复活是不行的", afterSecond.isDeleted)
        } finally {
            server.stop()
        }
    }

    /**
     * 回收站恢复也要传播：A 恢复并同步，B 同步后这篇回到主列表。
     *
     * 恢复是墓碑的**撤销**（rev 推进、墓碑清空）：只清本机的 is_deleted，
     * 另一端看到的还是「已删除」，恢复了也不传播。
     */
    @Test
    fun restoreClearsTombstoneOnTheOtherEnd() {
        val server = MiniWebDavServer()
        try {
            val dirA = tempDir()
            val storageA = NoteStorage(dirA)
            storageA.importNotes(listOf(note("n1", "标题", "正文")), now = 1)
            val stateA = SyncStateStore(dirA)
            // 删掉并同步一次。
            stateA.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(200)).getOrThrow()
            storageA.deleteNote("n1", now = 200).let { assertEquals(null, it) }
            val engineA = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateA, "device-a", storageA)
            engineA.push(storageA.snapshot().notes).getOrThrow()

            val dirB = tempDir()
            val storageB = NoteStorage(dirB)
            val stateB = SyncStateStore(dirB)
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b", storageB)
            engineB.pull(emptyList()).getOrThrow()
            assertTrue("先删到回收站", storageB.snapshot().notes.first { it.id == "n1" }.isDeleted)

            // A 端恢复并再同步一次。
            storageA.restoreNote("n1", now = 300).let { assertEquals(null, it) }
            // 恢复要**明确清掉**墓碑（普通编辑是 KEEP，两者语义不同）。
            stateA.touch("note", "n1", SyncStateStore.TombstoneUpdate.CLEAR).getOrThrow()
            val secondPush = engineA.push(storageA.snapshot().notes).getOrThrow()
            assertEquals("恢复也要推出去", 1, secondPush.uploaded)

            // B 端再拉：这篇必须回到主列表（isDeleted=false）。
            val secondPull = engineB.pull(emptyList()).getOrThrow()
            assertEquals(1, secondPull.applied)
            val restored = storageB.snapshot().notes.first { it.id == "n1" }
            assertTrue("恢复要传过来", !restored.isDeleted)
            assertEquals("删除时间要清掉", null, restored.deletedAt)
            // 同步状态里的墓碑也要清，否则下次拉取还当它是删的。
            val entity = stateB.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
            assertEquals("墓碑要清空", null, entity.deletedAt)
        } finally {
            server.stop()
        }
    }

    /**
     * 同一实体有 r9 与 r10 两版时，拉取必须按**数值修订**从旧到新处理。
     *
     * 字典序会把 r10 排在 r9 前面（`"r10" < "r9"`），旧的那版就会被当成与本端分叉的旧版，
     * 白白记一条冲突要用户去处理；更糟的情况是旧内容被当成新版应用，等于回滚。
     * 桌面 `sync_engine.go` 与 `sync_fix_test.go` 有同款守卫
     *（`TestSyncPullDoesNotRollBackWithTwoDigitRevisions`）。
     *
     * 注意**分片修订号取自同步状态计数器**（`sync_state.revision`），与笔记内容修订号
     * 是两套号：要让分片名出现两位数，同步状态得推进到 9 再推一次。
     * 场景按真实链路构造：先推 r9 留在远端，再改一版推 r10，
     * 此时远端同时有两版，按字典序就会出问题。
     */
    @Test
    fun pullDoesNotRollBackWithTwoDigitRevisions() {
        val server = MiniWebDavServer()
        try {
            // A 端：把同步状态推进到 9，写出第 9 版。
            val dirA = tempDir()
            val storageA = NoteStorage(dirA)
            val stateA = SyncStateStore(dirA)
            storageA.importNotes(listOf(note("n1", "第9版", "正文9")), now = 1)
            repeat(9) { stateA.touch("note", "n1").getOrThrow() }
            val engineA = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateA, "device-a", storageA)
            val push9 = engineA.push(storageA.snapshot().notes).getOrThrow()
            assertEquals("r9 应推上去", 1, push9.uploaded)
            assertEquals("远端分片名应是 r9", true, server.objectNames().first().contains("-r9."))

            // 再改一版并推：同步状态推到 10，远端此时同时有 r9 与 r10。
            storageA.applyEdit("n1", 1, "第10版", "正文10", now = 200).let {
                assertTrue("改版应成功", it is com.knowflick.app.domain.NoteSaveOutcome.Saved)
            }
            stateA.touch("note", "n1").getOrThrow()
            val push10 = engineA.push(storageA.snapshot().notes).getOrThrow()
            assertEquals("r10 应推上去", 1, push10.uploaded)
            assertEquals("远端应有两版", 2, server.objectNames().size)

            // B 端拉取：必须落在 r10，且不该冒出假冲突。
            val dirB = tempDir()
            val storageB = NoteStorage(dirB)
            val stateB = SyncStateStore(dirB)
            val engineB = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), stateB, "device-b", storageB)
            val pull = engineB.pull(emptyList()).getOrThrow()

            val applied = storageB.snapshot().notes.first { it.id == "n1" }
            assertEquals("应落在最新修订 r10，不能回滚到 r9", "第10版", applied.title)
            // 按 r9→r10 处理时两版基于同一基线，第二版是正常接续；
            // 按字典序（r10 在前）时 r9 会变成与本端分叉的旧版，白白记一条冲突。
            assertEquals("按数值修订处理不该产生冲突", 0, pull.conflicts)
        } finally {
            server.stop()
        }
    }

    /**
     * 应用远端变更前必须留下回退点（对应桌面 §1.5 的合并前快照）。
     *
     * 为什么安卓也需要：`applySyncedNote` 会覆盖本机笔记内容，而同步是唯一
     * 会「改坏已有数据」的功能——没有回退点，一次坏合并就是不可逆的。
     */
    @Test
    fun pullWritesRollbackPointBeforeApplying() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val dir = tempDir()
            val storage = NoteStorage(dir)
            // 本机先有内容，回退点才有意义。
            storage.importNotes(listOf(note("n0", "本机已有一篇", "正文")), now = 1)
            val state = SyncStateStore(dir)
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", storage)
            val pull = engine.pull(emptyList()).getOrThrow()
            assertEquals("应先应用一份", 1, pull.applied)
            assertEquals("应用后要留一个回退点", 1, storage.listSyncSnapshots().size)
        } finally {
            server.stop()
        }
    }

    /**
     * 空闲拉取（全都见过、什么都不应用）**不该**写回退点。
     *
     * 与桌面同一条理由：分片内容寻址、远端永不删除，按「有对象就写」会让
     * 每次同步都留一份，5 份轮转很快被耗尽，真需要回退时已经没有可用的了。
     */
    @Test
    fun idlePullDoesNotWriteRollbackPoint() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端标题", "远端正文"))).getOrThrow()

            val dir = tempDir()
            val storage = NoteStorage(dir)
            storage.importNotes(listOf(note("n0", "本机已有一篇", "正文")), now = 1)
            val state = SyncStateStore(dir)
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", storage)
            engine.pull(emptyList()).getOrThrow()
            assertEquals(1, storage.listSyncSnapshots().size)

            // 再拉一次：分片都见过，什么都不应用 —— 不该再留回退点。
            val again = engine.pull(emptyList(), now = System.currentTimeMillis() + 3_600_000).getOrThrow()
            assertEquals("空闲拉取不该应用", 0, again.applied)
            assertEquals("空闲拉取不该再写回退点", 1, storage.listSyncSnapshots().size)
        } finally {
            server.stop()
        }
    }

    /**
     * 一次拉取里应用多片，只留**一份**回退点。
     *
     * 回退点要的是「这次同步之前」的快照，不是「每处理一片之前」——
     * 每片都留一份的话，一次同步处理几十片会瞬间把 5 份轮转占满。
     *
     * 如实说明：这条断言观察的是**文件份数**，而同一 `now` 下文件名本就相同、
     * 重复写会互相覆盖，所以它并不能单独证明 `snapshotTaken` 那个守卫有效——
     * 守卫的实际价值是省掉重复拷贝。真正被守住的是「只在 apply 分支里写」
     * 这个位置，由 `idlePullDoesNotWriteRollbackPoint` 负责（把写入提到循环前
     * 会让那条立刻红）。
     */
    @Test
    fun onePullWithMultipleAppliesWritesOneRollbackPoint() {
        val server = MiniWebDavServer()
        try {
            val source = SyncStateStore(tempDir())
            source.touch("note", "n1").getOrThrow()
            source.touch("note", "n2").getOrThrow()
            SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), source, "device-a")
                .push(listOf(note("n1", "远端一", "正文一"), note("n2", "远端二", "正文二"))).getOrThrow()

            val dir = tempDir()
            val storage = NoteStorage(dir)
            storage.importNotes(listOf(note("n0", "本机已有一篇", "正文")), now = 1)
            val state = SyncStateStore(dir)
            val engine = SyncEngine(WebDavSyncAdapter(server.baseUrl, "u", "p"), state, "device-b", storage)
            val pull = engine.pull(emptyList()).getOrThrow()
            assertEquals("两片都应应用", 2, pull.applied)
            assertEquals("一次拉取只该留一份回退点", 1, storage.listSyncSnapshots().size)
        } finally {
            server.stop()
        }
    }

    /** 回退点按份数轮转：最多留 5 份，最新的不被删。 */
    @Test
    fun rollbackPointsRotateAtFive() {
        val dir = tempDir()
        val storage = NoteStorage(dir)
        storage.importNotes(listOf(note("n0", "标题", "正文")), now = 1)
        for (i in 1..8) {
            storage.writeSyncSnapshot(now = 1_000L + i)
        }
        val names = storage.listSyncSnapshots()
        assertEquals("最多保留 5 份", 5, names.size)
        assertEquals("应留下最新的那份", "notes-1008.json", names.first())
    }

    /** 还没有笔记文件时不写回退点，也不报错。 */
    @Test
    fun noRollbackPointWithoutNotesFile() {
        val storage = NoteStorage(tempDir())
        assertEquals(null, storage.writeSyncSnapshot(now = 1))
        assertEquals(0, storage.listSyncSnapshots().size)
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