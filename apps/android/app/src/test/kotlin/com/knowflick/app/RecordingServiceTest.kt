package com.knowflick.app

import android.app.NotificationManager
import android.content.Context
import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** 会议录音前台服务：启动后进入前台且通知挂在录音通道上；销毁时撤掉通知。 */
@Config(sdk = [35])
@RunWith(RobolectricTestRunner::class)
class RecordingServiceTest {

    @Test
    fun startCommandGoesForegroundWithRecordingNotification() {
        val controller = Robolectric.buildService(RecordingService::class.java)
        val service = controller.create().startCommand(0, 0).get()
        val shadow = shadowOf(service)
        val notification = shadow.lastForegroundNotification
        assertNotNull("启动后应挂上前台通知", notification)
        assertEquals(RecordingService.NOTIFICATION_ID, shadow.lastForegroundNotificationId)
        assertEquals(RecordingService.CHANNEL_ID, notification.channelId)
        assertTrue("正在录音的本地通知应带常驻标志", notification.flags and android.app.Notification.FLAG_ONGOING_EVENT != 0)

        val context = ApplicationProvider.getApplicationContext<Context>()
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val channel = manager.getNotificationChannel(RecordingService.CHANNEL_ID)
        assertNotNull("应创建录音通知通道", channel)

        controller.destroy()
        assertTrue("销毁服务后应撤掉前台通知", shadow.isForegroundStopped)
    }
}
