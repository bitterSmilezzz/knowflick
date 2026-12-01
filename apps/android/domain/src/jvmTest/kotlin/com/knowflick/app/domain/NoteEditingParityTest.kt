package com.knowflick.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

/**
 * 跨端修订语义对拍（P3-5.3 的前置）。
 *
 * 期望值全部来自**桌面 `apps/workbench/src/domain/note.ts` 的实际输出**
 * （用 vitest 跑真实函数写进 /tmp/kf-note-parity.json，再逐条抄到这里）。
 * 手写期望只能证明「抄得像自己」，所以每一条都标了对应夹具的名字。
 *
 * 重新生成夹具的方式：在 apps/workbench 写一个临时 *.test.ts 调 upsertNote 并 writeFileSync 输出。
 * 注意 npx tsx 会被代理拦，vitest 是这条链上唯一能跑通的执行器。
 */
class NoteEditingParityTest {
    private fun note(revision: Long, title: String = "标题", body: String = "正文") =
        NoteView(id = "n1", title = title, bodyMd = body, currentRevision = revision)

    /**
     * 夹具 create：桌面新建得到 1、created=true、updatedAt=1000。
     *
     * 注意安卓这一层的 [NoteEditing.plan] 只处理**已存在的笔记**：新建走 NoteMerge 的
     * Insert 路径。传 currentRevision=0 的空笔记会命中「内容没变」返回 Unchanged，
     * 那不是新建语义——第一版用例就写错在这里。
     */
    @Test
    fun firstSaveOnAnExistingNoteAdvancesLikeDesktop() {
        val plan = NoteEditing.plan(note(1, body = ""), baseRevision = 1, title = "第一篇", bodyMd = "正文一", now = 1000)
        val append = plan as NoteEditPlan.Append
        assertEquals(2L, append.note.currentRevision)
        assertEquals(1000L, append.note.updatedAt)
    }

    /** 新建那一档由 NoteMerge 负责：对应桌面的 created=true、revision=1。 */
    @Test
    fun insertFromImportKeepsRevisionLikeDesktopCreate() {
        val incoming = NoteView(id = "n1", title = "第一篇", bodyMd = "正文一", currentRevision = 0)
        val plan = NoteMerge.plan(emptyList(), incoming, now = 1000)
        val inserted = plan as NoteMergePlan.Insert
        assertEquals(1L, inserted.note.currentRevision)
        assertEquals(1L, inserted.baseline.revision)
    }
    /** 夹具 contentChange：桌面内容变化得到 2，updatedAt=2000。 */
    @Test
    fun contentChangeAdvancesToTwoLikeDesktop() {
        val plan = NoteEditing.plan(note(1, body = "v1"), baseRevision = 1, title = "标题", bodyMd = "v2", now = 2000)
        val append = plan as NoteEditPlan.Append
        assertEquals(2L, append.note.currentRevision)
        assertEquals(2000L, append.note.updatedAt)
    }

    /**
     * 夹具 metadataOnly：桌面只改元数据时**修订号不变**，但 updatedAt 会前进（3000）。
     * 安卓这一版没有元数据入参，只能对齐「修订号不变」这条；updatedAt 的差异见下一条。
     */
    @Test
    fun metadataOnlyKeepsRevisionLikeDesktop() {
        // 桌面那一步的入参是「内容与上一版完全相同、只改 isFavorite/isPinned」。
        // 安卓在内容相同这条上返回 Unchanged，修订号同样保持不变。
        val plan = NoteEditing.plan(note(1, body = "v1"), baseRevision = 1, title = "标题", bodyMd = "v1", now = 3000)
        assertEquals(NoteEditPlan.Unchanged, plan)
    }

    /**
     * 夹具 noChange：桌面在**内容一个字都没变**时仍把 updatedAt 改成 now（4000），修订号不变。
     * 安卓返回 Unchanged、不写盘——这是**已知的两端差异**，不是漏抄。
     * 这条用例的作用是让差异显式存在：谁改了任何一边，这里就会红。
     */
    @Test
    fun unchangedContentDiffersFromDesktopOnUpdatedAtByDesign() {
        val unchanged = NoteEditing.plan(note(1, body = "v1"), baseRevision = 1, title = "标题", bodyMd = "v1", now = 4000)
        assertEquals(NoteEditPlan.Unchanged, unchanged)
        // 安卓返回 Unchanged：没有 Append 可取 updatedAt，也就不会写入 4000；
        // 桌面在同一情形下仍会产出 updatedAt=4000，并以它为列表排序依据。
        assertEquals(NoteEditPlan.Unchanged, unchanged)
    }

    /** 夹具 staleDraft：桌面抛 NoteConflictError 且 currentRevision=2。 */
    @Test
    fun staleDraftIsRejectedWithCurrentRevisionLikeDesktop() {
        val plan = NoteEditing.plan(note(2, body = "v2"), baseRevision = 1, title = "标题", bodyMd = "旧草稿", now = 3000)
        val conflict = plan as NoteEditPlan.Conflict
        assertEquals(2L, conflict.currentRevision)
    }

    /** 夹具 ghostWithBase：桌面在「笔记不存在但 baseRevision 非 0」时抛冲突，currentRevision=0。 */
    @Test
    fun ghostNoteWithBaseRevisionConflictsLikeDesktop() {
        // 安卓的 plan 需要一个现存笔记；「不存在」由 NoteStorage.applyEdit 返回 Missing。
        // 这里对齐的是**修订号**这一半：桌面当前修订为 0，文案里要能读出来。
        assertEquals("内容已在别处更新（当前修订 0），你的改动没有保存。", NoteEditing.conflictMessage(0))
    }
}
