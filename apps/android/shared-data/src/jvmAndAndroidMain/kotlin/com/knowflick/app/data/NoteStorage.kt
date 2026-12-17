package com.knowflick.app.data

import com.knowflick.app.domain.NoteEditPlan
import com.knowflick.app.domain.NoteEditing
import com.knowflick.app.domain.NoteMerge
import com.knowflick.app.domain.NoteMergePlan
import com.knowflick.app.domain.NoteRevision
import com.knowflick.app.domain.NoteSaveOutcome
import com.knowflick.app.domain.NoteView
import java.io.File
import java.io.FileOutputStream
import java.nio.file.AtomicMoveNotSupportedException
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * 笔记的本地存储（P3-5.2）：`notes.local.json` 一个文件装**当前态 + 全部修订**。
 *
 * 为什么是一个文件而不是两个：契约要求「当前修订与历史同原子提交」——
 * 当前态写成功、修订没写进去（或反过来）会留下无法解释的状态：
 * 修订号推进了但历史里查不到那一版，用户点「恢复」时看到的版本对不上。
 * 一个文件 + 一次原子替换（临时文件 + fsync + ATOMIC_MOVE）就是最小的事务边界，
 * 不引入数据库、也不新增依赖。
 *
 * 目录由宿主注入（与 [CardStorage] 同一个 `filesDir/store`），本类只做纯 JVM 文件 IO，
 * 因此能在没有 Android 运行时的机器上直接跑 JVM 测试。
 *
 * 损坏处理是**保守**的：文件存在却解析不了（含某一条解不出来）时，
 * 只报错、**不做任何写入**——原文件留在盘上等人工处理。
 * 静默用空库覆盖，等于把用户唯一的一份笔记删掉。
 */
class NoteStorage(private val baseDir: File, private val backend: NoteBackend? = null) {

    init {
        baseDir.mkdirs()
    }

    /** 载入结果。error 非空表示读失败，界面要显示它而不是显示空列表。 */
    data class Snapshot(
        val notes: List<NoteView> = emptyList(),
        val revisions: List<NoteRevision> = emptyList(),
        val error: String? = null,
    )

    /** 导入回执：三类计数都要带出去，界面才能说清「哪几篇没进来、为什么」。 */
    data class ImportResult(
        val added: Int = 0,
        val unchanged: Int = 0,
        val keptLocal: Int = 0,
        val error: String? = null,
    )

    /** 文件存在但解析不了时置位；置位期间拒绝一切写入，避免覆盖掉唯一一份数据。 */
    @Volatile
    private var corruptionDetected = false

    private val file: File get() = File(baseDir, FILE_NAME)

    /** 读全部笔记与修订。读失败时返回带 error 的快照，不抛异常。 */
    @Synchronized
    fun snapshot(): Snapshot {
        val loaded = read() ?: return Snapshot(error = CORRUPT_MESSAGE)
        return Snapshot(notes = loaded.notes, revisions = loaded.revisions)
    }

    /**
     * 应用一次编辑（`note_upsert` 的本地版）：校验基修订号 → 追加修订 → 更新当前态，
     * 两件事在**一次原子写**里完成。
     *
     * 失败分三类，界面处置不同：冲突要提示「已在别处更新」并保留草稿；
     * 写盘失败要保留草稿；本地没这篇说明列表过期了。
     */
    @Synchronized
    fun applyEdit(
        noteId: String,
        baseRevision: Long,
        title: String,
        bodyMd: String,
        now: Long,
    ): NoteSaveOutcome {
        if (corruptionDetected) return NoteSaveOutcome.Failed(CORRUPT_MESSAGE)
        val loaded = read() ?: return NoteSaveOutcome.Failed(CORRUPT_MESSAGE)
        val current = loaded.notes.firstOrNull { it.id == noteId }
            ?: return NoteSaveOutcome.Missing(noteId)
        return when (val plan = NoteEditing.plan(current, baseRevision, title, bodyMd, now)) {
            NoteEditPlan.Unchanged -> NoteSaveOutcome.Unchanged
            is NoteEditPlan.Conflict -> NoteSaveOutcome.Conflict(plan.currentRevision)
            is NoteEditPlan.Append -> {
                val notes = loaded.notes.map { if (it.id == noteId) plan.note else it }
                val revisions = loaded.revisions + plan.revision
                val error = write(notes, revisions)
                if (error == null) NoteSaveOutcome.Saved(plan.note) else NoteSaveOutcome.Failed(error)
            }
        }
    }

    /**
     * 在应用远端变更**之前**留一份回退点（对应桌面 §1.5 的合并前快照）。
     *
     * 为什么安卓也需要：`applySyncedNote` 会覆盖本机笔记内容，而同步是唯一
     * 会「改坏已有数据」的功能——没有回退点，一次坏合并就是不可逆的。
     * 桌面那边用 `.kfbackup`（SQLite 库的一份完整快照）；安卓的权威副本就是
     * `notes.local.json` 这一个文件，所以回退点就是它的副本。
     *
     * 与桌面同一取舍：**只保留最近 [SyncSnapshotRetention] 份**，最新的一份不删。
     * 不无限攒：同步可以一天跑很多次，无上限只会占满磁盘且没人会翻第 50 份。
     *
     * 返回写出的文件路径；文件不存在（还没有笔记）时不写也不报错。
     */
    @Synchronized
    fun writeSyncSnapshot(now: Long): String? {
        val dir = File(baseDir, SYNC_SNAPSHOT_DIR)
        if (!dir.exists() && !dir.mkdirs()) return null
        // 文件名带毫秒：同一秒里连跑两次不会互相覆盖。
        val target = File(dir, "notes-" + now + ".json")
        return try {
            if (backend == null) {
                if (!file.exists()) return null
                file.copyTo(target, overwrite = true)
            } else {
                val loaded = read() ?: return null
                if (loaded.notes.isEmpty() && loaded.revisions.isEmpty()) return null
                val bytes = documentBytes(loaded.notes, loaded.revisions) ?: return null
                if (atomicWrite(target, bytes) != null) return null
            }
            pruneSyncSnapshots(dir)
            target.absolutePath
        } catch (_: Exception) {
            // 快照写不出来**不该拦住合并**在这里与桌面不同：桌面能中止，
            // 因为它有事务；安卓的写入是单文件原子替换，中止反而会让用户
            // 连「这次同步」都做不成。所以这里返回 null 让调用方记一条提示。
            null
        }
    }

    /**
     * 从某个同步回退点恢复（对应桌面 `RestoreMergeSnapshot`）。
     *
     * 三道检查，顺序不能换：
     *  1. **名字必须是回退点目录里的一个普通文件名**——不接受路径分隔符，
     *     否则 `../../notes.local.json` 之类能把库外的文件写进来；
     *  2. **文件必须能解析**——坏文件一律拒绝，绝不拿它覆盖权威副本；
     *  3. 覆盖用**原子替换**（同 [atomicWrite]），中途崩掉不会留下半截文件。
     *
     * 恢复是**整库回退**：它把回退点那一刻的笔记与历史整体换回来，
     * 回退点之后本机做的改动会一起没了。所以它只能是用户明确选择的动作，
     * 不能被同步流程自动触发。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     */
    @Synchronized
    fun restoreSyncSnapshot(name: String): String? {
        if (name.isBlank()) return "未指定要恢复的备份"
        if (name.contains("/") || name.contains("\\") || name.contains("..")) {
            return "备份名不合法：只能选回退点目录里的文件"
        }
        val dir = File(baseDir, SYNC_SNAPSHOT_DIR)
        val source = File(dir, name)
        if (!source.isFile) return "找不到这个回退点：$name"
        val bytes = try {
            source.readBytes()
        } catch (_: Exception) {
            return "读取回退点失败：$name"
        }
        // 先确认它解析得了：坏文件绝不能覆盖权威副本。
        val parsed = try {
            Json.parseToJsonElement(bytes.decodeToString())
        } catch (_: Exception) {
            return "回退点内容无法解析，已放弃恢复：$name"
        }
        if (parsed !is JsonObject || parsed["notes"] !is JsonArray || parsed["revisions"] !is JsonArray) {
            return "回退点内容不是完整的笔记备份，已放弃恢复：$name"
        }
        if (backend != null) {
            val document = parseDocument(bytes) ?: return "回退点内容无法解析，已放弃恢复：$name"
            return write(document.notes, document.revisions)
        }
        return atomicWrite(file, bytes)
    }

    /** 列出已有的同步回退点，从新到旧。 */
    fun listSyncSnapshots(): List<String> {
        val dir = File(baseDir, SYNC_SNAPSHOT_DIR)
        if (!dir.isDirectory) return emptyList()
        return (dir.listFiles() ?: emptyArray())
            .filter { it.isFile && it.name.endsWith(".json") }
            .sortedByDescending { it.name }
            .map { it.name }
    }

    /** 按份数轮转：留下最新的 retention 份（含最新那一份，不删它）。 */
    private fun pruneSyncSnapshots(dir: File) {
        val names = (dir.listFiles() ?: emptyArray())
            .filter { it.isFile && it.name.endsWith(".json") }
            .sortedBy { it.name }
        if (names.size <= SyncSnapshotRetention) return
        names.take(names.size - SyncSnapshotRetention).forEach { it.delete() }
    }

    /**
     * 把一篇笔记软删进回收站（P3-5.3 墓碑的**产生点**）。
     *
     * 与桌面 `Library.Delete` 同一口径，两条都很关键：
     *  - **不推进 currentRevision**：桌面就只写 is_deleted / deleted_at，
     *    current_revision 一个字节都不动。安卓若在这里 +1，
     *    同一篇笔记的 payload 在两端就不同，分片名随之不同（内容寻址）；
     *  - **不动历史行**：回收站不是一次编辑，note_revisions 里不该多出一版。
     *
     * 墓碑本身（同步状态里的 deleted_at）由调用方在同一时刻写入——
     * 这里只负责内容侧的删除态，两处用**同一个 now** 才能对上。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     */
    @Synchronized
    fun deleteNote(noteId: String, now: Long): String? {
        return setDeleted(noteId, deleted = true, now = now)
    }

    /**
     * 从回收站恢复一篇笔记。
     *
     * 与桌面 `Library.Restore` 同一口径：只清 is_deleted / deleted_at，
     * 不推进 currentRevision、不改 updatedAt。
     * 版本仍要在**同步状态**里推进（由调用方负责），否则另一端看到的还是「已删除」。
     */
    @Synchronized
    fun restoreNote(noteId: String, now: Long): String? {
        return setDeleted(noteId, deleted = false, now = now)
    }

    /**
     * 改删除态的共同实现。
     *
     * [now] 只在**进入**回收站时写进 deletedAt；恢复时清成 null，不留旧时间戳。
     * 已经处于目标状态时直接返回成功且不写盘：重复点「删除」不该产生多余的写入。
     */
    private fun setDeleted(noteId: String, deleted: Boolean, now: Long): String? {
        if (corruptionDetected) return CORRUPT_MESSAGE
        val loaded = read() ?: return CORRUPT_MESSAGE
        val current = loaded.notes.firstOrNull { it.id == noteId }
            ?: return "本机没有这篇笔记（$noteId）"
        if (current.isDeleted == deleted) return null
        val updated = current.copy(
            isDeleted = deleted,
            deletedAt = if (deleted) now else null,
        )
        // 历史行不动：删除不是一次编辑，回收站也不该在修订历史里多一版。
        return write(loaded.notes.map { if (it.id == noteId) updated else it }, loaded.revisions)
    }

    /**
     * 写入远端同步过来的一版笔记（P3-5.3）。
     *
     * 与 [applyEdit] 的差别正是同步与「用户编辑」的区别：
     *  - **不推进本端修订号**：远端那版自带修订号，本端不能自己加一，
     *    否则两端版本永远对不上（桌面 applyRemoteNoteForce 同一口径）；
     *  - **历史行只追加不删**：note_revisions 是 append-only；
     *  - 同版号内容不同时**拒绝**：那正是冲突，交给上层记冲突而不是静默改写。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     */
    @Synchronized
    fun applySyncedNote(remote: NoteView, now: Long): String? {
        return when (val outcome = applySyncedNoteOutcome(remote, now)) {
            NoteSyncOutcome.Applied -> null
            is NoteSyncOutcome.Conflict -> outcome.message
            is NoteSyncOutcome.Failed -> outcome.message
        }
    }

    /**
     * 同步写入的结果。
     *
     * 为什么分三类：上层要能区分「这是冲突，留着等人处理」与「这是真出错，整次同步该失败」。
     * 桌面那边两者是分开的——`errStaleShard` 与 `errShardHistoryDiverged` 都归为冲突，
     * 其余才是错误。安卓早先把两者都当成错误，一篇笔记冲突就会让**整批**拉取中断，
     * 同一批里其它笔记的改动全丢了。
     */
    sealed class NoteSyncOutcome {
        /** 写进去了。 */
        object Applied : NoteSyncOutcome()

        /** 与本机分叉：两份内容都要留着等人处理，不能静默选边。 */
        data class Conflict(val message: String) : NoteSyncOutcome()

        /** 真出错（文件损坏、写盘失败）：这次同步不算成功。 */
        data class Failed(val message: String) : NoteSyncOutcome()
    }

    /**
     * 写入远端同步过来的一版笔记，并说明是成功、冲突还是失败。
     *
     * 与 [applySyncedNote] 同一套语义，区别只是把结果分成三类，
     * 好让调用方能「记冲突并继续」而不是「整批失败」。
     */
    @Synchronized
    fun applySyncedNoteOutcome(remote: NoteView, now: Long): NoteSyncOutcome {
        if (corruptionDetected) return NoteSyncOutcome.Failed(CORRUPT_MESSAGE)
        val loaded = read() ?: return NoteSyncOutcome.Failed(CORRUPT_MESSAGE)
        val current = loaded.notes.firstOrNull { it.id == remote.id }
        val notes = if (current == null) {
            loaded.notes + remote
        } else {
            if (current.currentRevision > remote.currentRevision) {
                // 远端这一版比本端旧：不覆盖。桌面那边也禁止把修订号改小。
                // 这算冲突而不是错误——桌面那边把 errStaleShard 也归到冲突。
                return NoteSyncOutcome.Conflict("远端这一版比本端旧，已保留本机内容")
            }
            if (current.currentRevision == remote.currentRevision &&
                (current.title != remote.title || current.bodyMd != remote.bodyMd)) {
                // 同版号内容不同：这是冲突，上层会记冲突，不在这里静默选边。
                return NoteSyncOutcome.Conflict("同一修订号内容不同，需要人工合并")
            }
            loaded.notes.map { if (it.id == remote.id) remote else it }
        }
        val revisions = loaded.revisions + NoteRevision(
            noteId = remote.id,
            revision = remote.currentRevision,
            title = remote.title,
            bodyMd = remote.bodyMd,
            savedAt = now,
        )
        val error = write(notes, revisions)
        return if (error == null) NoteSyncOutcome.Applied else NoteSyncOutcome.Failed(error)
    }

    /**
     * 强制写入远端那一版——「采用远端」这个**用户明确选择**的落库路径。
     *
     * 与 [applySyncedNoteOutcome] 的唯一区别是**不再拒绝同修订号内容不同**：
     * 拉取是自动应用，遇到历史分歧必须停下记冲突；但用户在冲突面板点了
     * 「采用远端」，那就是他要的结果，仍按拉取的保护拒绝会让这条冲突永远处理不掉
     * （桌面实测过这个死循环，见 applyRemoteNoteForce 的注释）。
     *
     * 仍然保留两条底线：
     *  - **不把修订号改小**：改小会让历史、备份校验与编辑 CAS 全部错位；
     *    远端版本更旧时用本端修订号写远端内容（与桌面 force 分支同一处理）。
     *  - **历史只追加不改写**：同版号已有别的历史行时保留原行——历史记的是
     *    「当时写下的内容」，不该被后来的取舍改写。代价是此时当前修订那一版
     *    的历史行与当前内容不一致，这与桌面「采纳远端」的语义相同，不是可以消除的 bug。
     */
    @Synchronized
    fun applySyncedNoteForce(remote: NoteView, now: Long): String? {
        if (corruptionDetected) return CORRUPT_MESSAGE
        val loaded = read() ?: return CORRUPT_MESSAGE
        val current = loaded.notes.firstOrNull { it.id == remote.id }
        val revision = if (current != null && remote.currentRevision < current.currentRevision) {
            current.currentRevision
        } else {
            maxOf(remote.currentRevision, 1)
        }
        val written = remote.copy(currentRevision = revision)
        val notes = if (current == null) {
            loaded.notes + written
        } else {
            loaded.notes.map { if (it.id == remote.id) written else it }
        }
        // 历史只追加：同一 (noteId, revision) 已有行时不再写第二行。
        val exists = loaded.revisions.any { it.noteId == written.id && it.revision == revision }
        val revisions = if (exists) {
            loaded.revisions
        } else {
            loaded.revisions + NoteRevision(
                noteId = written.id,
                revision = revision,
                title = written.title,
                bodyMd = written.bodyMd,
                savedAt = now,
            )
        }
        return write(notes, revisions)
    }

    /**
     * 导入一批笔记：只插入本地没有的 id，已有的一律**保留本地**（见 [NoteMerge]）。
     * 一条都没新增时不写盘——重复导入不该产生多余的写入，也不该推进任何修订。
     */
    @Synchronized
    fun importNotes(imported: List<NoteView>, now: Long): ImportResult {
        if (imported.isEmpty()) return ImportResult()
        if (corruptionDetected) return ImportResult(error = CORRUPT_MESSAGE)
        val loaded = read() ?: return ImportResult(error = CORRUPT_MESSAGE)
        val notes = loaded.notes.toMutableList()
        val revisions = loaded.revisions.toMutableList()
        var added = 0
        var unchanged = 0
        var keptLocal = 0
        // 逐条累积进 notes：同一份文件里出现重复 id 时，第二条也会走「本地已有」的判断，
        // 否则同一批导入能把同一篇插两次。
        imported.forEach { incoming ->
            when (val plan = NoteMerge.plan(notes, incoming, now)) {
                is NoteMergePlan.Insert -> {
                    notes += plan.note
                    revisions += plan.baseline
                    added++
                }
                NoteMergePlan.Unchanged -> unchanged++
                is NoteMergePlan.KeptLocal -> keptLocal++
            }
        }
        if (added == 0) return ImportResult(unchanged = unchanged, keptLocal = keptLocal)
        val error = write(notes, revisions)
        return if (error == null) {
            ImportResult(added = added, unchanged = unchanged, keptLocal = keptLocal)
        } else {
            // 写失败 = 一条都没进去，计数如实归零，错误原样带出。
            ImportResult(error = error)
        }
    }

    // ---------- 文件读写 ----------

    private class Loaded(val notes: List<NoteView>, val revisions: List<NoteRevision>)

    /**
     * 读文件；null 表示「文件在，但读不出来」。
     *
     * 条目级失败也按整份损坏处理（不像导入那样逐条挽救）：这是本机的**权威副本**，
     * 跳过坏条目再写回，等于把那一篇永久删掉。
     */
    private fun read(): Loaded? {
        if (backend != null) {
            val result = backend.read()
            return result.fold(
                onSuccess = { Loaded(it.notes, it.revisions) },
                onFailure = { markCorrupt() },
            )
        }
        if (!file.exists()) return Loaded(emptyList(), emptyList())
        val bytes = try {
            if (file.isFile) file.readBytes() else null
        } catch (_: Exception) {
            null
        } ?: return markCorrupt()
        return parseDocument(bytes) ?: markCorrupt()
    }

    private fun parseDocument(bytes: ByteArray): Loaded? {
        val root = runCatching { Json.parseToJsonElement(bytes.decodeToString()) }.getOrNull()
        val obj = root as? JsonObject ?: return null
        val notesArray = obj["notes"] as? JsonArray ?: return null
        val revisionsArray = obj["revisions"] as? JsonArray ?: return null
        val notes = ArrayList<NoteView>(notesArray.size)
        notesArray.forEach { element ->
            notes += NoteJson.decodeNote(element) ?: return null
        }
        val revisions = ArrayList<NoteRevision>(revisionsArray.size)
        revisionsArray.forEach { element ->
            revisions += NoteJson.decodeRevision(element) ?: return null
        }
        return Loaded(notes, revisions)
    }

    private fun markCorrupt(): Loaded? {
        corruptionDetected = true
        return null
    }

    private fun documentBytes(notes: List<NoteView>, revisions: List<NoteRevision>): ByteArray? {
        val root = buildJsonObject {
            put("schema", SCHEMA)
            put("notes", buildJsonArray { notes.forEach { add(NoteJson.encodeNote(it)) } })
            put("revisions", buildJsonArray { revisions.forEach { add(NoteJson.encodeRevision(it)) } })
        }
        return try {
            Json.encodeToString(JsonElement.serializer(), root).toByteArray(Charsets.UTF_8)
        } catch (_: Exception) {
            null
        }
    }

    /** 整库原子写。返回 null 表示成功，否则是可展示的失败原因。 */
    private fun write(notes: List<NoteView>, revisions: List<NoteRevision>): String? {
        if (backend != null) return backend.write(notes, revisions)
        val bytes = documentBytes(notes, revisions) ?: return "笔记编码失败：无法序列化笔记"
        return atomicWrite(file, bytes)
    }

    /**
     * 同目录临时文件 + fsync + 原子替换。
     *
     * 与 [CardStorage] 的写入手法一致（那边是私有方法，抽公共函数会动到已验收的卡库写入路径，
     * 超出本次笔记改动的范围）；取舍也一致：rename 之后不对父目录 fsync，
     * 极端掉电可能退回上一版，但不会出现「当前态与历史不一致」的半截文件。
     */
    private fun atomicWrite(target: File, data: ByteArray): String? {
        if (!baseDir.exists() && !baseDir.mkdirs()) return "无法创建存储目录"
        val temp = File(baseDir, ".${target.name}.${java.util.UUID.randomUUID()}.tmp")
        return try {
            FileOutputStream(temp).use { stream ->
                stream.write(data)
                stream.flush()
                stream.fd.sync()
            }
            try {
                Files.move(
                    temp.toPath(),
                    target.toPath(),
                    StandardCopyOption.ATOMIC_MOVE,
                    StandardCopyOption.REPLACE_EXISTING,
                )
            } catch (_: AtomicMoveNotSupportedException) {
                Files.move(temp.toPath(), target.toPath(), StandardCopyOption.REPLACE_EXISTING)
            }
            null
        } catch (e: Exception) {
            e.message ?: "未知写入失败"
        } finally {
            if (temp.exists()) temp.delete()
        }
    }

    companion object {
        /** 本机笔记文件；与卡库同目录，但**不与 cards.json 合并**——两者的修订语义完全不同。 */
        const val FILE_NAME = "notes.local.json"

        /** 同步回退点目录（对应桌面 `sync-snapshots/`）。 */
        const val SYNC_SNAPSHOT_DIR = "sync-snapshots"

        /** 保留的同步回退点份数；与桌面 `SyncSnapshotRetention` 同值。 */
        const val SyncSnapshotRetention = 5

        /** 文件结构版本，留给以后的迁移（当前只认 1）。 */
        const val SCHEMA = 1

        const val CORRUPT_MESSAGE =
            "本地笔记文件无法解析。已保留原文件、未做任何写入；请先备份该文件再处理。"
    }
}
