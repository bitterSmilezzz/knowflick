package com.knowflick.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Log
import androidx.core.app.NotificationCompat

/**
 * 会议录音前台服务（D-01 第三阶段）：把正在录音的进程提升为前台并在通知栏常驻「正在录音」，
 * 避免切到后台或锁屏时被系统冻结/回收（3 小时长录音的后台策略）。
 *
 * 采集本身仍由 [RecordingController] 负责（MediaRecorder 在同一进程内），本服务只做前台保护与通知。
 * 启动失败（权限/厂商策略）不影响应用内录音，由调用方降级为仅前台录音。
 */
class RecordingService : Service() {

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val notification = buildNotification()
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE)
            } else {
                startForeground(NOTIFICATION_ID, notification)
            }
            START_NOT_STICKY
        } catch (error: Exception) {
            // 前台化被拒（如 Android 14 麦克风前台权限/厂商策略）：停止服务，录音本身仍可继续。
            Log.w(TAG, "会议录音前台服务启动失败", error)
            stopSelf()
            START_NOT_STICKY
        }
    }

    override fun onDestroy() {
        stopForegroundCompat()
        super.onDestroy()
    }

    private fun stopForegroundCompat() {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
                stopForeground(STOP_FOREGROUND_REMOVE)
            } else {
                @Suppress("DEPRECATION")
                stopForeground(true)
            }
        } catch (_: Exception) {
            // 服务被系统直接销毁时无需再清理通知。
        }
    }

    private fun createChannel() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
        val channel = NotificationChannel(
            CHANNEL_ID,
            "会议录音",
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = "录制会议时在通知栏保持录音提示"
            setShowBadge(false)
        }
        manager.createNotificationChannel(channel)
    }

    private fun buildNotification(): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentIntent = PendingIntent.getActivity(
            this,
            0,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher)
            .setContentTitle("正在录音")
            .setContentText("会议录音进行中，返回应用可暂停或停止")
            .setContentIntent(contentIntent)
            .setOngoing(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    companion object {
        private const val TAG = "RecordingService"
        const val CHANNEL_ID = "meeting_recording"
        const val NOTIFICATION_ID = 4311

        /** 开始录音后调用：尝试把进程提升为前台（失败不影响录音本身）。 */
        fun start(context: Context) {
            runCatching {
                val intent = Intent(context.applicationContext, RecordingService::class.java)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    context.applicationContext.startForegroundService(intent)
                } else {
                    context.applicationContext.startService(intent)
                }
            }.onFailure { Log.w(TAG, "请求启动会议录音前台服务失败", it) }
        }

        /** 录音停止/取消/离开录音屏时调用：撤掉通知并结束前台服务。 */
        fun stop(context: Context) {
            runCatching {
                context.applicationContext.stopService(Intent(context.applicationContext, RecordingService::class.java))
            }
        }
    }
}
