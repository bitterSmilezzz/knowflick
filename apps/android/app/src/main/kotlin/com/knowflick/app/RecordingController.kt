package com.knowflick.app

import android.content.Context
import android.media.MediaRecorder
import android.os.Build
import android.os.SystemClock
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * 原生会议录音控制器（D-01 第三阶段：原生录音）。
 *
 * 只负责采集并保存为应用私有目录下的 m4a（AAC）；转写、纪要与跨端同步在后续阶段接入。
 * 录音在应用前台进行，离开录音屏时取消未完成的录音并删除半成品，避免留下损坏文件。
 */
class RecordingController(private val context: Context) {

    data class SavedRecording(val file: File, val durationMs: Long)

    data class RecordingInfo(val name: String, val sizeBytes: Long, val savedAt: Long)

    private var recorder: MediaRecorder? = null
    private var currentFile: File? = null
    private var startedAt = 0L
    private var pausedAt = 0L
    private var pausedTotal = 0L

    val isRecording: Boolean get() = recorder != null

    private fun recordingsDir(): File = File(context.filesDir, DIR_NAME).apply { mkdirs() }

    fun start(): Result<File> {
        if (recorder != null) return Result.failure(IllegalStateException("已经在录音"))
        val dir = recordingsDir()
        val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
        var file = File(dir, "rec-$stamp.m4a")
        var suffix = 1
        while (file.exists()) {
            file = File(dir, "rec-$stamp-${suffix++}.m4a")
        }
        val rec = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            MediaRecorder(context)
        } else {
            @Suppress("DEPRECATION")
            MediaRecorder()
        }
        return try {
            rec.setAudioSource(MediaRecorder.AudioSource.MIC)
            rec.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            rec.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            rec.setAudioEncodingBitRate(64_000)
            rec.setAudioSamplingRate(44_100)
            rec.setOutputFile(file.absolutePath)
            rec.prepare()
            rec.start()
            recorder = rec
            currentFile = file
            startedAt = SystemClock.elapsedRealtime()
            pausedAt = 0L
            pausedTotal = 0L
            Result.success(file)
        } catch (_: Exception) {
            runCatching { rec.release() }
            file.delete()
            recorder = null
            currentFile = null
            Result.failure(IllegalStateException("无法开始录音，请检查麦克风权限或被其他应用占用"))
        }
    }

    fun pause(): Boolean {
        val rec = recorder ?: return false
        if (pausedAt > 0L) return true
        return try {
            rec.pause()
            pausedAt = SystemClock.elapsedRealtime()
            true
        } catch (_: Exception) {
            false
        }
    }

    fun resume(): Boolean {
        val rec = recorder ?: return false
        if (pausedAt == 0L) return true
        return try {
            rec.resume()
            pausedTotal += SystemClock.elapsedRealtime() - pausedAt
            pausedAt = 0L
            true
        } catch (_: Exception) {
            false
        }
    }

    fun elapsedMs(): Long {
        if (!isRecording) return 0L
        val now = if (pausedAt > 0L) pausedAt else SystemClock.elapsedRealtime()
        return (now - startedAt - pausedTotal).coerceAtLeast(0L)
    }

    fun stop(): Result<SavedRecording> {
        val rec = recorder ?: return Result.failure(IllegalStateException("当前没有在录音"))
        val file = currentFile
        val duration = elapsedMs()
        val wasPaused = pausedAt > 0L
        var stopError: Exception? = null
        try {
            if (wasPaused) runCatching { rec.resume() }
            rec.stop()
        } catch (error: Exception) {
            stopError = error
        } finally {
            runCatching { rec.reset() }
            runCatching { rec.release() }
            recorder = null
            currentFile = null
            startedAt = 0L
            pausedAt = 0L
            pausedTotal = 0L
        }
        if (file == null || stopError != null || !file.exists() || file.length() == 0L) {
            file?.delete()
            return Result.failure(IllegalStateException("录音时间太短或没有录到声音，未保存"))
        }
        return Result.success(SavedRecording(file, duration))
    }

    /** 取消并删除未完成的录音（退出界面或异常中断时调用）。 */
    fun cancel() {
        val rec = recorder ?: return
        val file = currentFile
        runCatching { rec.stop() }
        runCatching { rec.reset() }
        runCatching { rec.release() }
        recorder = null
        currentFile = null
        startedAt = 0L
        pausedAt = 0L
        pausedTotal = 0L
        file?.delete()
    }

    fun listRecordings(): List<RecordingInfo> {
        val dir = File(context.filesDir, DIR_NAME)
        if (!dir.isDirectory) return emptyList()
        return dir.listFiles()
            ?.filter { it.isFile && it.name.endsWith(".m4a") }
            ?.sortedByDescending { it.lastModified() }
            ?.map { RecordingInfo(it.name, it.length(), it.lastModified()) }
            ?: emptyList()
    }

    fun readRecording(name: String): ByteArray? {
        if (name.contains('/') || name.contains('\\') || !name.endsWith(".m4a")) return null
        val dir = File(context.filesDir, DIR_NAME)
        val target = File(dir, name)
        if (!target.isFile) return null
        return runCatching { target.readBytes() }.getOrNull()
    }

    fun deleteRecording(name: String): Boolean {
        if (name.contains('/') || name.contains('\\') || !name.endsWith(".m4a")) return false
        val dir = File(context.filesDir, DIR_NAME)
        val target = File(dir, name)
        return target.isFile && target.delete()
    }

    /** 转写结果落盘为与录音同名的 .txt（同目录，UTF-8，原子替换）。 */
    fun saveTranscript(name: String, text: String): Boolean {
        if (name.contains('/') || name.contains('\\') || !name.endsWith(".m4a")) return false
        val dir = recordingsDir()
        val target = File(dir, name.removeSuffix(".m4a") + ".txt")
        val temp = File(dir, "." + target.name + ".tmp")
        return try {
            temp.writeText(text, Charsets.UTF_8)
            java.nio.file.Files.move(
                temp.toPath(),
                target.toPath(),
                java.nio.file.StandardCopyOption.REPLACE_EXISTING,
            )
            true
        } catch (_: Exception) {
            temp.delete()
            false
        }
    }

    fun readTranscript(name: String): String? {
        if (name.contains('/') || name.contains('\\') || !name.endsWith(".m4a")) return null
        val target = File(File(context.filesDir, DIR_NAME), name.removeSuffix(".m4a") + ".txt")
        if (!target.isFile) return null
        return runCatching { target.readText(Charsets.UTF_8) }.getOrNull()
    }

    companion object {
        const val DIR_NAME = "recordings"
    }
}
