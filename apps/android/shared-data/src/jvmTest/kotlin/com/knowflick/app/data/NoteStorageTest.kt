package com.knowflick.app.data

import com.knowflick.app.domain.NoteSaveOutcome
import com.knowflick.app.domain.NoteView
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 笔记本地存储（P3-5.2）。
 *
 * 这里钉住的是「重启后还在不在」与「历史有没有跟当前态一起落盘」——
 * 两者都是界面看不出来的性质：界面只知道自己刚保存过，看不出磁盘上是不是半截状态。
 * 比较文件是否变化时用**字节内容**而不是 mtime：Linux 的 mtime 粒度约 4ms，
 * 两次不同写入可能拿到同一个时间戳（本仓踩过，见 AGENTS.md「已知陷阱」）。
 */
class NoteStorageTest {

    private val baseDir = File(System.getProperty("java.io.tmpdir"), "knowflick-note-test-" + System.nanoTime())
    private val storage = NoteStorage(baseDir)
    private val file: File get() = File(baseDir, NoteStorage.FILE_NAME)

    @AfterTest
    fun cleanUp() {
        baseDir.deleteRecursively()
    }

    private fun imported(
        id: String = "n1",
        title: String = "桌面标题",
        bodyMd: String = "桌面正文",
        revision: Long = 7,
    ) = NoteView(id = id, title = title, bodyMd = bodyMd, currentRevision = revision, updatedAt = 50)

    /** 导入即落盘：换一个实例（等价于重启）还能读到，且修订号原样保留。 */
    @Test
    fun importPersistsAcrossRestart() {
        val result = storage.importNotes(listOf(imported()), now = 1_000)
        assertEquals(1, result.added)
        assertNull(result.error)
        assertTrue(file.isFile, "导入后必须留下笔记文件")

        val reopened = NoteStorage(baseDir).snapshot()
        assertNull(reopened.error)
        assertEquals(listOf("n1"), reopened.notes.map { it.id })
        assertEquals("桌面标题", reopened.notes[0].title)
        assertEquals(7, reopened.notes[0].currentRevision)
        // 基线修订行：修订号与当前态对齐，否则「当前修订 7、历史 0 条」之后再也读不到前 7 版。
        assertEquals(1, reopened.revisions.size)
        assertEquals(7, reopened.revisions[0].revision)
        assertEquals("桌面正文", reopened.revisions[0].bodyMd)
    }

    /** 编辑后重启仍在，修订推进一版，历史里两版都在（当前态与历史同一次写入）。 */
    @Test
    fun editPersistsWithHistory() {
        storage.importNotes(listOf(imported()), now = 1_000)
        val outcome = storage.applyEdit("n1", baseRevision = 7, title = "改过的标题", bodyMd = "改过的正文", now = 2_000)
        assertTrue(outcome is NoteSaveOutcome.Saved, "正常保存应成功，实际：$outcome")
        assertEquals(8, (outcome as NoteSaveOutcome.Saved).note.currentRevision)

        val reopened = NoteStorage(baseDir).snapshot()
        assertEquals("改过的标题", reopened.notes[0].title)
        assertEquals("改过的正文", reopened.notes[0].bodyMd)
        assertEquals(8, reopened.notes[0].currentRevision)
        assertEquals(listOf(7L, 8L), reopened.revisions.map { it.revision })
        assertEquals("改过的正文", reopened.revisions[1].bodyMd)
        // 旧版本没被改写：append-only 才谈得上「回退」。
        assertEquals("桌面正文", reopened.revisions[0].bodyMd)
    }

    /** 一个文件装当前态与历史：不允许出现「当前态写了、修订没写」的第二份文件。 */
    @Test
    fun currentStateAndHistoryShareOneFile() {
        storage.importNotes(listOf(imported()), now = 1_000)
        storage.applyEdit("n1", baseRevision = 7, title = "二版", bodyMd = "二版正文", now = 2_000)

        val files = baseDir.listFiles()?.map { it.name }?.sorted() ?: emptyList()
        assertEquals(listOf(NoteStorage.FILE_NAME), files, "笔记不该产生第二个数据文件，实际：$files")
        val raw = file.readText()
        assertTrue(raw.contains("\"notes\""), "文件里应有当前态")
        assertTrue(raw.contains("\"revisions\""), "同一个文件里应有历史")
    }

    /** 旧草稿：拒绝保存，磁盘一个字节都不动。 */
    @Test
    fun staleDraftIsRejectedWithoutWriting() {
        storage.importNotes(listOf(imported()), now = 1_000)
        storage.applyEdit("n1", baseRevision = 7, title = "第一改", bodyMd = "A", now = 2_000)
        val before = file.readBytes()

        val outcome = storage.applyEdit("n1", baseRevision = 7, title = "旧草稿", bodyMd = "B", now = 3_000)
        assertEquals(NoteSaveOutcome.Conflict(8), outcome)
        assertTrue(before.contentEquals(file.readBytes()), "被拒绝的保存不能改动磁盘")
    }

    /** 内容没变：不写盘（修订号也不推进），避免历史里堆相同版本。 */
    @Test
    fun unchangedContentDoesNotWrite() {
        storage.importNotes(listOf(imported()), now = 1_000)
        val before = file.readBytes()
        val outcome = storage.applyEdit("n1", baseRevision = 7, title = "桌面标题", bodyMd = "桌面正文", now = 9_000)
        assertEquals(NoteSaveOutcome.Unchanged, outcome)
        assertTrue(before.contentEquals(file.readBytes()), "没有变化就不该写盘")
    }

    /**
     * 重复导入不覆盖本地改动——本次最要紧的一条。
     * 用户先在手机上改，再导入一次桌面文件（或重复导入同一个文件），本地内容必须还在。
     */
    @Test
    fun repeatedImportKeepsLocalEdits() {
        storage.importNotes(listOf(imported()), now = 1_000)
        storage.applyEdit("n1", baseRevision = 7, title = "手机上改的", bodyMd = "手机正文", now = 2_000)

        val result = storage.importNotes(listOf(imported()), now = 3_000)
        assertEquals(0, result.added)
        assertEquals(1, result.keptLocal)
        assertEquals(0, result.unchanged)

        val snapshot = storage.snapshot()
        assertEquals("手机上改的", snapshot.notes[0].title)
        assertEquals("手机正文", snapshot.notes[0].bodyMd)
        assertEquals(8, snapshot.notes[0].currentRevision)
        assertEquals(listOf(7L, 8L), snapshot.revisions.map { it.revision })
    }

    /** 重复导入未改过的笔记：算「已在本地」，不新增也不重复插入。 */
    @Test
    fun importingSameFileTwiceDoesNotDuplicate() {
        storage.importNotes(listOf(imported()), now = 1_000)
        val before = file.readBytes()
        val result = storage.importNotes(listOf(imported()), now = 2_000)
        assertEquals(0, result.added)
        assertEquals(1, result.unchanged)
        assertEquals(1, storage.snapshot().notes.size)
        assertTrue(before.contentEquals(file.readBytes()), "重复导入没有变化时不该写盘")
    }

    /** 同一批里出现重复 id：第二条也走「本地已有」判断，不会插两次。 */
    @Test
    fun duplicateIdsInsideOneBatchInsertOnce() {
        val result = storage.importNotes(listOf(imported(), imported()), now = 1_000)
        assertEquals(1, result.added)
        assertEquals(1, result.unchanged)
        assertEquals(1, storage.snapshot().notes.size)
        assertEquals(1, storage.snapshot().revisions.size)
    }

    /** 已导入修订号继续往上走：7 导入 → 8、9，不回退也不复用。 */
    @Test
    fun revisionsKeepCountingFromImportedNumber() {
        storage.importNotes(listOf(imported(revision = 7)), now = 1_000)
        storage.applyEdit("n1", baseRevision = 7, title = "v8", bodyMd = "v8", now = 2_000)
        storage.applyEdit("n1", baseRevision = 8, title = "v9", bodyMd = "v9", now = 3_000)
        assertEquals(9, storage.snapshot().notes[0].currentRevision)
        assertEquals(listOf(7L, 8L, 9L), storage.snapshot().revisions.map { it.revision })
    }

    /** 本地没有这篇：报 Missing，不凭空写一条修订。 */
    @Test
    fun editingUnknownNoteIsReported() {
        storage.importNotes(listOf(imported()), now = 1_000)
        val outcome = storage.applyEdit("nope", baseRevision = 1, title = "x", bodyMd = "y", now = 2_000)
        assertEquals(NoteSaveOutcome.Missing("nope"), outcome)
    }

    /**
     * 文件坏了：如实报错、拒绝写入，原文件一个字节都不动。
     *
     * 静默当空库再写回，等于把用户唯一一份笔记删掉——这是最不能接受的失败方式。
     */
    @Test
    fun corruptFileIsReportedAndNeverOverwritten() {
        baseDir.mkdirs()
        val garbage = "{ 这不是笔记文件".toByteArray()
        file.writeBytes(garbage)

        val snapshot = NoteStorage(baseDir).snapshot()
        assertNotNull(snapshot.error, "坏文件必须报错而不是显示空列表")
        assertEquals(0, snapshot.notes.size)

        val storage = NoteStorage(baseDir)
        val outcome = storage.applyEdit("n1", baseRevision = 1, title = "x", bodyMd = "y", now = 1)
        assertTrue(outcome is NoteSaveOutcome.Failed, "坏文件期间必须拒绝写入，实际：$outcome")
        val importedResult = storage.importNotes(listOf(imported()), now = 2)
        assertNotNull(importedResult.error, "坏文件期间导入也要报错")
        assertTrue(garbage.contentEquals(file.readBytes()), "原文件必须原样保留")
    }

    /** 坏条目也按整份损坏处理：跳过坏条目再写回会把那一篇永久删掉。 */
    @Test
    fun singleBadEntryBlocksWrites() {
        baseDir.mkdirs()
        file.writeText("""{"schema":1,"notes":[{"title":"缺 id"}],"revisions":[]}""")
        val snapshot = NoteStorage(baseDir).snapshot()
        assertNotNull(snapshot.error)
        val outcome = NoteStorage(baseDir).applyEdit("n1", 1, "x", "y", 1)
        assertTrue(outcome is NoteSaveOutcome.Failed)
    }

    // ---------- 同步写入（P3-5.3） ----------

    /**
     * 同步写入**不推进本端修订号**：远端那版自带修订号，本端自己加一的话，
     * 两端版本永远对不上（桌面 applyRemoteNoteForce 同一口径）。
     */
    @Test
    fun syncedWriteDoesNotAdvanceLocalRevision() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        val remote = local.copy(title = "远端标题", bodyMd = "远端正文", currentRevision = 9)
        val error = storage.applySyncedNote(remote, now = 2)
        assertNull(error, "同步写入不该失败：$error")
        val snapshot = storage.snapshot()
        val applied = snapshot.notes.first { it.id == local.id }
        assertEquals(applied.title, "远端标题")
        assertEquals(applied.bodyMd, "远端正文")
        assertEquals(applied.currentRevision, 9L)
        assertTrue(snapshot.revisions.any { it.noteId == local.id && it.revision == 9L }, "历史里也要留这一版")
    }

    /** 同修订号内容不同：那是冲突，必须拒绝而不是静默选边。 */
    @Test
    fun syncedWriteRejectsSameRevisionWithDifferentContent() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        val remote = local.copy(title = "另一份标题")
        val error = storage.applySyncedNote(remote, now = 2)
        assertNotNull(error, "同修订号内容不同必须拒绝")
        val applied = storage.snapshot().notes.first { it.id == local.id }
        assertEquals(applied.title, local.title, "拒绝后本地内容不能变")
    }

    /** 远端比本端旧：不覆盖（修订号只增不减）。 */
    @Test
    fun syncedWriteKeepsNewerLocalContent() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        val newer = local.copy(title = "本机更新的标题", currentRevision = local.currentRevision + 1)
        storage.applySyncedNote(newer, now = 2)
        val remote = local.copy(title = "远端旧标题", currentRevision = 1)
        val error = storage.applySyncedNote(remote, now = 3)
        assertNotNull(error, "远端更旧必须被拒")
        val applied = storage.snapshot().notes.first { it.id == local.id }
        assertEquals(applied.title, "本机更新的标题")
    }

    /**
     * 删除是软删：内容与历史都不动，只写删除态。
     *
     * **不推进 currentRevision** 是硬要求：桌面 `Library.Delete` 就只写
     * is_deleted / deleted_at。安卓若在这里 +1，同一笔记的 payload 在两端字节不同、
     * 分片名随之不同，两端就互相看不见对方的分片（内容寻址）。
     */
    @Test
    fun deleteMarksTombstoneWithoutAdvancingRevision() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        val before = storage.snapshot()
        assertNull(storage.deleteNote(local.id, now = 500), "删除不该失败")
        val after = storage.snapshot()
        val deleted = after.notes.first { it.id == local.id }
        assertTrue(deleted.isDeleted, "删除态要置上")
        assertEquals(500L, deleted.deletedAt, "删除时间要落")
        assertEquals(before.notes[0].currentRevision, deleted.currentRevision, "修订号不许变")
        assertEquals(before.revisions.size, after.revisions.size, "删除不是编辑，历史不该多一版")
    }

    /** 恢复是墓碑的撤销：删除态清空、修订号同样不动。 */
    @Test
    fun restoreClearsTombstoneWithoutAdvancingRevision() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        val before = storage.snapshot()
        assertNull(storage.deleteNote(local.id, now = 500), "删除不该失败")
        assertNull(storage.restoreNote(local.id, now = 600), "恢复不该失败")
        val restored = storage.snapshot().notes.first { it.id == local.id }
        assertTrue(!restored.isDeleted, "恢复后回到主列表")
        assertNull(restored.deletedAt, "删除时间要清干净")
        assertEquals(before.notes[0].currentRevision, restored.currentRevision, "修订号不许变")
    }

    /** 重复点「删除」不该产生多余的写入。 */
    @Test
    fun repeatedDeleteIsNoOp() {
        val local = imported()
        storage.importNotes(listOf(local), now = 1)
        assertNull(storage.deleteNote(local.id, now = 500), "删除不该失败")
        val once = storage.snapshot()
        assertNull(storage.deleteNote(local.id, now = 900), "重复删除不该失败")
        val twice = storage.snapshot()
        assertEquals(once.notes, twice.notes, "重复删除不该改内容")
        assertEquals(500L, twice.notes[0].deletedAt, "保留第一次的删除时间")
    }

    /** 删除本机没有的笔记要报错，不能静默成功。 */
    @Test
    fun deleteMissingNoteReportsError() {
        val error = storage.deleteNote("不存在", now = 500)
        assertTrue(error != null, "必须报错，否则用户以为删掉了")
    }

    /** 空目录：能正常读成空集，不算错误（第一次打开应用就是这种状态）。 */
    @Test
    fun missingFileIsEmptyNotError() {
        val snapshot = storage.snapshot()
        assertNull(snapshot.error)
        assertEquals(0, snapshot.notes.size)
        assertEquals(0, snapshot.revisions.size)
        assertFalse(file.exists(), "只读不该顺手建文件")
    }
}
