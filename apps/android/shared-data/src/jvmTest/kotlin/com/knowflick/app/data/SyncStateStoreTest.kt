package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class SyncStateStoreTest {

    private fun tempDir(): File = File.createTempFile("sync-state", "").apply { delete(); mkdirs() }

    @Test
    fun firstTouchStartsAtOneAndMarksDirty() {
        val store = SyncStateStore(tempDir())
        val revision = store.touch("note", "n1").getOrThrow()
        assertEquals(1, revision)
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertTrue("本端写必须置脏，否则推送收不到", entity.localDirty)
        assertEquals(null, entity.syncedRevision)
    }

    // 修订号只增不减：回退会让历史与基线全部错位。
    @Test
    fun touchAlwaysAdvancesRevision() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1").getOrThrow()
        assertEquals(2, store.touch("note", "n1").getOrThrow())
        assertEquals(3, store.touch("note", "n1").getOrThrow())
    }

    // 只清脏不记基线时，下次拉取认不出「本端已越过的那一版」。
    @Test
    fun acknowledgeRecordsBaselineAndClearsDirty() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1").getOrThrow()
        store.acknowledge("note", "n1", syncedRevision = 2, baseFingerprint = "abc123").getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals(2L, entity.syncedRevision)
        assertEquals("abc123", entity.baseFingerprint)
        assertFalse("确认对齐后应清脏", entity.localDirty)
    }

    // 远端先到、本端从未写过：仍要落一行，否则下一次推送不知道基线在哪。
    @Test
    fun acknowledgeCreatesRowWhenNeverWrittenLocally() {
        val store = SyncStateStore(tempDir())
        store.acknowledge("note", "n2", syncedRevision = 5, baseFingerprint = "def456").getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n2"))
        assertEquals(5L, entity.revision)
        assertEquals(5L, entity.syncedRevision)
        assertFalse(entity.localDirty)
    }

    /**
     * KEEP 必须保住本端墓碑：推送后确认时若把墓碑抹掉，
     * 本机删掉的笔记下一轮拉取会被远端「还活着」的内容复活。
     */
    /**
     * 普通内容编辑**不能**抹掉墓碑。
     *
     * 墓碑是「跨设备声明这篇已不存在」，笔记内容与删除态是两个独立事实。
     * 编辑只改内容、不改删除态，所以同步状态里的 deleted_at 也要留着——
     * 抹掉的话推出去的分片不再带删除标记，另一端会当成普通编辑，
     * **删除就永远传不过去**。
     */
    @Test
    fun touchKeepsTombstoneOnOrdinaryEdit() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(200)).getOrThrow()
        store.touch("note", "n1").getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals("编辑不该抹掉墓碑", 200L, entity.deletedAt)
    }

    /** 恢复要明确清掉墓碑。 */
    @Test
    fun touchClearRemovesTombstone() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(200)).getOrThrow()
        store.touch("note", "n1", SyncStateStore.TombstoneUpdate.CLEAR).getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertNull("恢复要清掉墓碑", entity.deletedAt)
    }

    @Test
    fun acknowledgeKeepPreservesTombstone() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(999)).getOrThrow()
        store.acknowledge(
            "note", "n1", syncedRevision = 1, baseFingerprint = "abc",
            deletedAt = SyncStateStore.TombstoneUpdate.KEEP,
        ).getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals("KEEP 不该动墓碑", 999L, entity.deletedAt)
    }

    /** SET(null) 是「明确没有墓碑」：另一端恢复到主列表时本机也要跟着恢复。 */
    @Test
    fun acknowledgeSetNullClearsTombstone() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1", SyncStateStore.TombstoneUpdate.SET(999)).getOrThrow()
        store.acknowledge(
            "note", "n1", syncedRevision = 2, baseFingerprint = "abc",
            deletedAt = SyncStateStore.TombstoneUpdate.SET(null),
        ).getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals("SET(null) 要清墓碑", null, entity.deletedAt)
    }

    /** 确认对齐时版本取最大值：版本只增不减。 */
    @Test
    fun acknowledgeKeepsTheHigherRevision() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1").getOrThrow()
        store.touch("note", "n1").getOrThrow()
        store.touch("note", "n1").getOrThrow()
        store.acknowledge("note", "n1", syncedRevision = 1, baseFingerprint = "abc").getOrThrow()
        val entity = store.load().getOrThrow().entities.getValue(SyncStateStore.keyOf("note", "n1"))
        assertEquals("远端版本更低时不该把本端版本改小", 3L, entity.revision)
    }

    @Test
    fun seenShardsAccumulateAndDedupe() {
        val store = SyncStateStore(tempDir())
        store.rememberShard("note-n1-r1.abc").getOrThrow()
        store.rememberShard("note-n1-r1.abc").getOrThrow()
        store.rememberShard("note-n1-r2.def").getOrThrow()
        assertTrue(store.hasSeenShard("note-n1-r1.abc").getOrThrow())
        assertTrue(store.hasSeenShard("note-n1-r2.def").getOrThrow())
        assertFalse(store.hasSeenShard("note-n1-r9.ghi").getOrThrow())
        assertEquals(2, store.load().getOrThrow().seenShards.size)
    }

    // 回执与实体存在同一个文件里，但必须互不干扰：
    // 实体键是 kind/id，回执是分片名，两者不能串味。
    @Test
    fun shardReceiptsDoNotDisturbEntities() {
        val store = SyncStateStore(tempDir())
        store.touch("note", "n1").getOrThrow()
        store.rememberShard("note/n1").getOrThrow()
        val snapshot = store.load().getOrThrow()
        assertEquals(1, snapshot.entities.size)
        assertEquals(listOf("note/n1"), snapshot.seenShards)
    }

    // 损坏文件不能被当成「什么都没改过」：那会让同步漏推全部本地内容。
    @Test
    fun corruptFileReportsErrorInsteadOfEmptyState() {
        val dir = tempDir()
        File(dir, SyncStateStore.FILE_NAME).writeText("{ 不是对象 }")
        val store = SyncStateStore(dir)
        assertTrue("损坏必须报错", store.load().isFailure)
        assertTrue("损坏时不该写入", store.touch("note", "n1").isFailure)
        assertTrue(store.rememberShard("x").isFailure)
    }

    @Test
    fun survivesReload() {
        val dir = tempDir()
        SyncStateStore(dir).touch("note", "n1").getOrThrow()
        val reopened = SyncStateStore(dir).load().getOrThrow()
        assertTrue(reopened.entities.containsKey(SyncStateStore.keyOf("note", "n1")))
    }
}