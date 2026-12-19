package com.knowflick.app.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import com.knowflick.app.RecordingController
import com.knowflick.app.RecordingService
import com.knowflick.app.ui.common.PlatformBackHandler
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 原生会议录音（D-01 第三阶段）：申请麦克风权限、开始/暂停/继续/停止保存，列出本机已存录音。
 * 本屏只做采集与本地保存；转写、纪要与同步由后续阶段接入。
 */
@Composable
fun RecordingScreen(
    onExit: () -> Unit,
    onTranscribe: suspend (name: String, audio: ByteArray) -> Result<String> = { _, _ ->
        Result.failure(IllegalStateException("当前端暂不支持录音转写"))
    },
) {
    val context = LocalContext.current
    val controller = remember { RecordingController(context.applicationContext) }
    val scope = rememberCoroutineScope()
    var hasPermission by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) ==
                PackageManager.PERMISSION_GRANTED,
        )
    }
    var recording by remember { mutableStateOf(false) }
    var paused by remember { mutableStateOf(false) }
    var elapsedMs by remember { mutableLongStateOf(0L) }
    var error by remember { mutableStateOf<String?>(null) }
    var notice by remember { mutableStateOf<String?>(null) }
    var recordings by remember { mutableStateOf(controller.listRecordings()) }
    var transcribingName by remember { mutableStateOf<String?>(null) }
    var transcriptName by remember { mutableStateOf<String?>(null) }
    var transcriptText by remember { mutableStateOf<String?>(null) }
    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        hasPermission = granted
        if (!granted) {
            error = "需要麦克风权限才能录音；可在系统设置中重新授权"
        }
    }

    PlatformBackHandler { onExit() }
    DisposableEffect(Unit) {
        onDispose {
            controller.cancel()
            RecordingService.stop(context)
        }
    }
    LaunchedEffect(recording, paused) {
        while (recording && !paused) {
            elapsedMs = controller.elapsedMs()
            delay(200)
        }
    }

    fun beginRecording() {
        controller.start().fold(
            onSuccess = {
                recording = true
                paused = false
                elapsedMs = 0L
                error = null
                notice = null
                // 提升为前台服务：切后台/锁屏时（3 小时长录音）不被系统冻结。
                RecordingService.start(context)
            },
            onFailure = { error = it.message ?: "无法开始录音" },
        )
    }

    fun stopRecording() {
        RecordingService.stop(context)
        controller.stop().fold(
            onSuccess = { saved ->
                recording = false
                paused = false
                elapsedMs = saved.durationMs
                notice = "已保存：${saved.file.name}"
                error = null
                recordings = controller.listRecordings()
            },
            onFailure = { failure ->
                recording = false
                paused = false
                elapsedMs = 0L
                error = failure.message ?: "录音保存失败"
                recordings = controller.listRecordings()
            },
        )
    }

    fun leave() {
        controller.cancel()
        RecordingService.stop(context)
        onExit()
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = { leave() }) {
                Icon(
                    Icons.Filled.Close,
                    contentDescription = "退出录音",
                    tint = MaterialTheme.colorScheme.onBackground,
                )
            }
            Text(
                "会议录音",
                color = MaterialTheme.colorScheme.onBackground,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Serif,
            )
            Spacer(Modifier.width(8.dp))
            Box(
                Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .background(
                        if (recording && !paused) EditorialColor.aiAmber.copy(alpha = 0.16f)
                        else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.06f),
                    )
                    .padding(horizontal = 6.dp, vertical = 2.dp),
            ) {
                Text(
                    if (recording) (if (paused) "已暂停" else "录音中") else "待机",
                    color = if (recording && !paused) EditorialColor.aiAmber
                    else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }

        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 8.dp),
        ) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f))
                    .border(
                        1.dp,
                        MaterialTheme.colorScheme.onBackground.copy(alpha = 0.10f),
                        RoundedCornerShape(14.dp),
                    )
                    .padding(horizontal = 16.dp, vertical = 20.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    formatDuration(elapsedMs),
                    color = MaterialTheme.colorScheme.onBackground,
                    fontSize = 42.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Spacer(Modifier.height(6.dp))
                Text(
                    "录音仅保存在本机应用私有目录；转写、纪要与同步将在后续阶段接入。",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.6f),
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(16.dp))
                if (!hasPermission) {
                    Text(
                        "首次录音需要授予麦克风权限",
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.7f),
                        fontSize = 12.sp,
                    )
                    Spacer(Modifier.height(8.dp))
                }
                Row(
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (!recording) {
                        Button(
                            onClick = {
                                if (hasPermission) {
                                    beginRecording()
                                } else {
                                    permissionLauncher.launch(Manifest.permission.RECORD_AUDIO)
                                }
                            },
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.onBackground,
                                contentColor = MaterialTheme.colorScheme.background,
                            ),
                        ) {
                            Text(if (hasPermission) "开始录音" else "授权麦克风并录音", fontSize = 13.sp)
                        }
                    } else {
                        OutlinedButton(
                            onClick = {
                                if (paused) {
                                    if (controller.resume()) paused = false
                                } else if (controller.pause()) {
                                    paused = true
                                }
                            },
                        ) {
                            Text(if (paused) "继续" else "暂停", fontSize = 13.sp)
                        }
                        Button(
                            onClick = { stopRecording() },
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.onBackground,
                                contentColor = MaterialTheme.colorScheme.background,
                            ),
                        ) {
                            Text("停止并保存", fontSize = 13.sp)
                        }
                    }
                }
                error?.let {
                    Spacer(Modifier.height(10.dp))
                    Text(it, color = MaterialTheme.colorScheme.error, fontSize = 12.sp)
                }
                notice?.let {
                    Spacer(Modifier.height(10.dp))
                    Text(it, color = EditorialColor.likeGreen, fontSize = 12.sp)
                }
            }

            Spacer(Modifier.height(18.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "已保存的录音（${recordings.size}）",
                    color = MaterialTheme.colorScheme.onBackground,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.weight(1f))
                TextButton(onClick = { recordings = controller.listRecordings() }) {
                    Text("刷新", fontSize = 12.sp)
                }
            }
            if (recordings.isEmpty()) {
                Text(
                    "还没有录音",
                    color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                    fontSize = 12.sp,
                    modifier = Modifier.padding(vertical = 12.dp),
                )
            } else {
                for (item in recordings) {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(vertical = 4.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(
                                item.name,
                                color = MaterialTheme.colorScheme.onBackground,
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace,
                            )
                            Spacer(Modifier.height(2.dp))
                            Text(
                                "${formatSize(item.sizeBytes)} · ${formatSavedAt(item.savedAt)}",
                                color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.55f),
                                fontSize = 11.sp,
                            )
                        }
                        TextButton(
                            enabled = transcribingName == null,
                            onClick = {
                                val bytes = controller.readRecording(item.name)
                                if (bytes == null) {
                                    error = "录音文件不存在或无法读取"
                                } else {
                                    transcribingName = item.name
                                    error = null
                                    notice = "正在转写 ${item.name}…"
                                    scope.launch {
                                        val result = onTranscribe(item.name, bytes)
                                        transcribingName = null
                                        result.fold(
                                            onSuccess = { text ->
                                                val saved = controller.saveTranscript(item.name, text)
                                                transcriptName = item.name
                                                transcriptText = text
                                                notice = if (saved) "转写完成并已保存文本" else "转写完成，但文本保存失败"
                                                error = null
                                            },
                                            onFailure = { failure ->
                                                error = failure.message ?: "录音转写失败"
                                                notice = null
                                            },
                                        )
                                    }
                                }
                            },
                        ) {
                            Text(if (transcribingName == item.name) "转写中…" else "转写", fontSize = 12.sp)
                        }
                        TextButton(
                            onClick = {
                                val bytes = controller.readRecording(item.name)
                                if (bytes == null) {
                                    error = "录音文件不存在或无法读取"
                                } else {
                                    com.knowflick.app.export.ArchiveExportManager.createShareIntent(
                                        context = context,
                                        filename = item.name,
                                        mimeType = "audio/mp4",
                                        bytes = bytes,
                                        chooserTitle = "分享录音",
                                    ).fold(
                                        onSuccess = { intent ->
                                            runCatching { context.startActivity(intent) }
                                                .onFailure { error = "没有可用的应用接收分享" }
                                        },
                                        onFailure = { error = it.message ?: "分享失败" },
                                    )
                                }
                            },
                        ) {
                            Text("分享", fontSize = 12.sp)
                        }
                        TextButton(
                            onClick = {
                                controller.deleteRecording(item.name)
                                recordings = controller.listRecordings()
                            },
                        ) {
                            Text("删除", fontSize = 12.sp)
                        }
                    }
                }
            }
            transcriptText?.let { text ->
                Spacer(Modifier.height(14.dp))
                Column(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(MaterialTheme.colorScheme.onBackground.copy(alpha = 0.04f))
                        .border(
                            1.dp,
                            MaterialTheme.colorScheme.onBackground.copy(alpha = 0.10f),
                            RoundedCornerShape(12.dp),
                        )
                        .padding(12.dp),
                ) {
                    Text(
                        "转写结果 · ${transcriptName.orEmpty()}",
                        color = MaterialTheme.colorScheme.onBackground,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text,
                        color = MaterialTheme.colorScheme.onBackground.copy(alpha = 0.82f),
                        fontSize = 12.sp,
                        lineHeight = 18.sp,
                    )
                }
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}

private fun formatDuration(ms: Long): String {
    val totalSeconds = (ms / 1000).coerceAtLeast(0L)
    val minutes = totalSeconds / 60
    val seconds = totalSeconds % 60
    return "%02d:%02d".format(minutes, seconds)
}

private fun formatSize(bytes: Long): String {
    return if (bytes >= 1024 * 1024) {
        "%.1f MB".format(bytes / 1024.0 / 1024.0)
    } else {
        "${(bytes + 1023) / 1024} KB"
    }
}

private fun formatSavedAt(timestampMs: Long): String {
    return SimpleDateFormat("MM-dd HH:mm", Locale.getDefault()).format(Date(timestampMs))
}
