package com.knowflick.app.data

import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.buildJsonArray

/**
 * 把本机笔记编成桌面能读回的两份文件（P3-5.3 之前的必要一环）。
 *
 * 为什么必须有这一环：安卓能读、能编辑之后，改完的东西回不到桌面——
 * 它只读 notes.json、从不写回，用户在安卓上写的内容等于进了孤岛。
 * 在没有同步通道之前，导出文件是唯一能把这些内容带回去的方式。
 *
 * 产出的形状与桌面导出完全一致（字段名、数组形态），所以桌面「导入备份」
 * 那条路径能直接吃下它：
 *   - notes.json：笔记数组（当前态）；
 *   - note_revisions.json：修订数组，供桌面校验「当前修订那一版的历史行与当前态一致」。
 *
 * 不做的事：不打包成 .kfbackup（那是完整备份，还需要素材、卡片、设置等），
 * 只导出笔记这两份，如实说明范围。
 */
object NoteExport {
    /** 导出结果：两份文本 + 各自条数，回执要说清导出了什么。 */
    data class Bundle(
        val notesJson: String,
        val revisionsJson: String,
        val noteCount: Int,
        val revisionCount: Int,
        /** 非空表示有笔记缺少当前修订的历史行；桌面会因此拒绝该包的校验。 */
        val warning: String? = null,
    )

    /**
     * 编码。顺序固定：
     *   - 笔记按 id 排序——同一份内容每次导出应是同一份字节，便于用户比对；
     *   - 修订按 (noteId, revision) 排序，与桌面 note_revisions.json 的读法一致。
     *
     * 警告不是为了好看：桌面 validateNoteRevisions 要求「当前修订那一版的历史行
     * 必须与当前态一致」，缺了它整包会被拒绝恢复。与其让用户到桌面才发现，
     * 不如在导出时就说清是哪几篇。
     */
    fun encode(notes: List<NoteView>, revisions: List<NoteRevision>): Bundle {
        val sortedNotes = notes.sortedBy { it.id }
        val sortedRevisions = revisions.sortedWith(compareBy({ it.noteId }, { it.revision }))
        val notesArray: JsonArray = buildJsonArray {
            sortedNotes.forEach { add(NoteJson.encodeNote(it)) }
        }
        val revisionsArray: JsonArray = buildJsonArray {
            sortedRevisions.forEach { add(NoteJson.encodeRevision(it)) }
        }
        // 这里**不再**检查「当前修订那一版是否有历史行」。
        //
        // 我曾按「桌面 validateNoteRevisions 要求当前修订必须有历史行」的前提加过 warning，
        // 后来用桌面真实校验逐条试过：它只校验**存在的那一行**与当前态是否一致
        // （revision == currentRevision 时才比 title/bodyMd），没遇到那一行就不检查。
        // Go 侧 validateRevisions 同一规则。也就是说缺当前版历史行**不会**导致拒绝，
        // 让它报警只会逼用户为一个不存在的错误去重存一遍。
        // 真正会被拒的是「同一版号内容对不上」，那已在编码前不可能发生（本机数据自洽）。
        return Bundle(
            notesJson = Json.encodeToString(JsonArray.serializer(), notesArray),
            revisionsJson = Json.encodeToString(JsonArray.serializer(), revisionsArray),
            noteCount = sortedNotes.size,
            revisionCount = sortedRevisions.size,
            warning = null,
        )
    }
}
