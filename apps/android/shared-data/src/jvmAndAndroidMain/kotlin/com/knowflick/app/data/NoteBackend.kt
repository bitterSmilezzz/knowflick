package com.knowflick.app.data

import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteView

/** 笔记权威副本的后端：默认 JSON 文件用于共享测试/桌面宿主，Android 注入 SQLite 实现。 */
interface NoteBackend {
    data class Document(val notes: List<NoteView>, val revisions: List<NoteRevision>)

    fun read(): Result<Document>

    /** 整库原子提交（当前态与修订一起）；返回 null 表示成功，否则是可展示的失败原因。 */
    fun write(notes: List<NoteView>, revisions: List<NoteRevision>): String?
}
