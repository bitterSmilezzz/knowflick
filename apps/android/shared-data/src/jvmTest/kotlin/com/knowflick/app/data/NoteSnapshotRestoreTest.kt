package com.knowflick.app.data

import com.knowflick.app.domain.NoteView
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 同步回退点的恢复（P3-5.3）。
 *
 * 回退点是「同步唯一会改坏已有数据」这件事的安全网：写出来还不够，
 * **没有恢复入口就等于没写**——用户出问题时找不到路可回。
 */
class NoteSnapshotRestoreTest {

    private val dir: File = File.createTempFile("note-snapshot", "").apply { delete(); mkdirs() }
    private val storage = NoteStorage(dir)

    @AfterTest
    fun cleanup() {
        dir.deleteRecursively()
    }

    private fun note(id: String, title: String, revision: Long = 1) = NoteView(
        id = id, title = title, bodyMd = "正文 " + title,
        currentRevision = revision, createdAt = 10, updatedAt = 20,
    )

    /** 恢复后内容要回到回退点那一刻的样子。 */
    @Test
    fun restoreBringsBackTheSnapshotContent() {
        storage.importNotes(listOf(note("n1", "同步前的标题")), now = 1)
        val snapshot = storage.writeSyncSnapshot(now = 1_000)
        assertNotNull(snapshot, "应写出回退点")

        // 同步把内容改掉了。
        storage.applySyncedNoteOutcome(note("n1", "同步后的标题", revision = 2), now = 2)
        assertEquals("同步后的标题", storage.snapshot().notes.first { it.id == "n1" }.title)

        assertNull(storage.restoreSyncSnapshot(File(snapshot!!).name), "恢复应成功")
        val after = storage.snapshot()
        assertEquals("同步前的标题", after.notes.first { it.id == "n1" }.title, "应回到同步前")
        assertEquals(1, after.revisions.size, "历史也要一起回来")
    }

    /**
     * 名字里带路径的一律拒绝——否则能把库外的文件写进来。
     *
     * 桌面那边有 `validateMergeSnapshotPath` 专门守这个，安卓不能少。
     */
    @Test
    fun rejectsPathLikeNames() {
        for (name in listOf("../notes.local.json", "..\\notes.local.json", "sub/notes.json", "..")) {
            val error = storage.restoreSyncSnapshot(name)
            assertTrue(error != null, "必须拒绝：" + name)
            // 必须是「名字不合法」被拒，而不是「文件恰好不存在」被拒——
            // 后者会让这条用例在**去掉路径校验**时照样绿，等于没守住。
            assertTrue(
                error != null && error.contains("不合法"),
                "应因名字不合法被拒，得到：" + error,
            )
        }    }

    /** 坏回退点不能覆盖权威副本。 */
    @Test
    fun rejectsCorruptSnapshotWithoutTouchingLibrary() {
        storage.importNotes(listOf(note("n1", "原来的标题")), now = 1)
        val snapshotDir = File(dir, NoteStorage.SYNC_SNAPSHOT_DIR)
        snapshotDir.mkdirs()
        File(snapshotDir, "notes-999.json").writeText("{ 这不是合法 JSON")

        val error = storage.restoreSyncSnapshot("notes-999.json")
        assertTrue(error != null, "坏文件必须拒绝")
        assertEquals(
            "原来的标题",
            storage.snapshot().notes.first { it.id == "n1" }.title,
            "拒绝后本机内容不能变",
        )
    }

    /** 内容不完整（不是笔记备份结构）也要拒绝。 */
    @Test
    fun rejectsSnapshotThatIsNotANoteBackup() {
        storage.importNotes(listOf(note("n1", "原来的标题")), now = 1)
        val snapshotDir = File(dir, NoteStorage.SYNC_SNAPSHOT_DIR)
        snapshotDir.mkdirs()
        File(snapshotDir, "notes-888.json").writeText("{\"schema\":1}")

        val error = storage.restoreSyncSnapshot("notes-888.json")
        assertTrue(error != null, "结构不对必须拒绝")
        assertEquals(
            "原来的标题",
            storage.snapshot().notes.first { it.id == "n1" }.title,
            "拒绝后本机内容不能变",
        )
    }

    /** 找不到的回退点要报错，不能静默成功。 */
    @Test
    fun reportsMissingSnapshot() {
        val error = storage.restoreSyncSnapshot("notes-404.json")
        assertTrue(error != null, "找不到必须报错")
    }

    /** 还没有笔记文件时写不出回退点，也不该报错。 */
    @Test
    fun noSnapshotWithoutLibrary() {
        val empty = NoteStorage(File(dir, "empty"))
        assertNull(empty.writeSyncSnapshot(now = 1), "没有笔记就不该写回退点")
        assertEquals(0, empty.listSyncSnapshots().size)
    }
}
