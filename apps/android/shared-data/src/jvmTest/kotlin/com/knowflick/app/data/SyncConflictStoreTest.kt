package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** 冲突副本的落盘行为（P3-5.3）。 */
class SyncConflictStoreTest {

    private fun tempDir(): File = File.createTempFile("sync-conflicts", "").apply { delete(); mkdirs() }

    private fun conflict(id: String, remote: String = "远端内容", at: Long = 5) =
        SyncConflictStore.Conflict(
            kind = "note",
            id = id,
            localJson = "本地内容",
            remoteJson = remote,
            localRevision = 1,
            remoteRevision = 2,
            detectedAt = at,
        )

    @Test
    fun recordsAndReadsBack() {
        val store = SyncConflictStore(tempDir())
        store.record(conflict("n1")).getOrThrow()
        val loaded = store.load().getOrThrow()
        assertEquals(1, loaded.size)
        assertEquals("n1", loaded[0].id)
        assertTrue("远端内容必须留住", loaded[0].remoteJson.contains("远端内容"))
    }

    /**
     * 同一实体只留最新一条：旧那条指向的是已被超越的版本，
     * 既没法有意义地「采纳」，又会让用户反复处理同一件事。
     */
    @Test
    fun keepsOnlyLatestPerEntity() {
        val store = SyncConflictStore(tempDir())
        store.record(conflict("n1", remote = "旧远端", at = 1)).getOrThrow()
        store.record(conflict("n1", remote = "新远端", at = 2)).getOrThrow()
        val loaded = store.load().getOrThrow()
        assertEquals(1, loaded.size)
        assertTrue("应是较新的那条", loaded[0].remoteJson.contains("新远端"))
    }

    @Test
    fun resolveRemovesTheEntry() {
        val store = SyncConflictStore(tempDir())
        store.record(conflict("n1")).getOrThrow()
        store.record(conflict("n2")).getOrThrow()
        store.resolve("note", "n1").getOrThrow()
        val loaded = store.load().getOrThrow()
        assertEquals(1, loaded.size)
        assertEquals("n2", loaded[0].id)
    }

    /**
     * 损坏必须报错而不是返回空表：空表会让界面显示「没有冲突」，
     * 而实际是冲突记录读不出来了——用户以为没事，远端那份内容却已无人处理。
     */
    @Test
    fun corruptFileReportsErrorInsteadOfEmpty() {
        val dir = tempDir()
        File(dir, SyncConflictStore.FILE_NAME).writeText("{ 不是数组 }")
        val store = SyncConflictStore(dir)
        assertTrue("损坏必须报错", store.load().isFailure)
        assertEquals("读不出来时计数用 -1，不能显示成 0", -1, store.countOrError())
    }

    @Test
    fun emptyStoreCountsZero() {
        assertEquals(0, SyncConflictStore(tempDir()).countOrError())
    }
}
