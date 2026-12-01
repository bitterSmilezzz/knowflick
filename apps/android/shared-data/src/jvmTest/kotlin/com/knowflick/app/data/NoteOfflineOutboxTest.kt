package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

class NoteOfflineOutboxTest {

    @Test
    fun markDirtyAndClear() {
        val dir = File.createTempFile("outbox", "").apply { delete(); mkdirs() }
        val box = NoteOfflineOutbox(dir)
        assertEquals(0, box.count())
        box.markDirty("n1")
        box.markDirty("n1")
        assertEquals(1, box.count())
        box.markDirty("n2")
        assertEquals(2, box.count())
        box.clear()
        assertEquals(0, box.count())
    }

    @Test
    fun survivesReload() {
        val dir = File.createTempFile("outbox", "2").apply { delete(); mkdirs() }
        NoteOfflineOutbox(dir).markDirty("a")
        assertEquals(listOf("a"), NoteOfflineOutbox(dir).pendingIds())
    }
}