package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class NoteOfflineOutboxTest {

    private fun tempDir(): File = File.createTempFile("outbox", "").apply { delete(); mkdirs() }

    @Test
    fun markDirtyAndClear() {
        val box = NoteOfflineOutbox(tempDir())
        assertEquals(0, box.countOrError())
        assertTrue(box.markDirty("n1"))
        assertTrue(box.markDirty("n1"))
        assertEquals(1, box.countOrError())
        assertTrue(box.markDirty("n2"))
        assertEquals(2, box.countOrError())
        assertTrue(box.clear())
        assertEquals(0, box.countOrError())
    }

    @Test
    fun survivesReload() {
        val dir = tempDir()
        assertTrue(NoteOfflineOutbox(dir).markDirty("a"))
        assertEquals(listOf("a"), NoteOfflineOutbox(dir).pendingIds().getOrThrow())
    }

    // 损坏文件不能被当成「0 篇待回传」：那会让用户以为改动已经回传完毕。
    @Test
    fun corruptFileReportsErrorNotZero() {
        val dir = tempDir()
        File(dir, NoteOfflineOutbox.FILE_NAME).writeText("{ 不是数组 }")
        val box = NoteOfflineOutbox(dir)
        assertEquals(-1, box.countOrError())
        assertTrue(box.pendingIds().isFailure)
        assertFalse(box.markDirty("n1"))
    }
}