package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class SyncConfigStoreTest {

    private fun tempDir(): File = File.createTempFile("sync-config", "").apply { delete(); mkdirs() }

    @Test
    fun emptyWhenMissingAndNotConfigured() {
        val store = SyncConfigStore(tempDir())
        val config = store.load().getOrThrow()
        assertEquals("", config.baseUrl)
        assertFalse("没有地址就不算配好", config.isConfigured)
    }

    @Test
    fun savesAndReloads() {
        val dir = tempDir()
        SyncConfigStore(dir).save(SyncConfigStore.Config(baseUrl = "https://cloud.test/dav/", username = "alice", deviceId = "device-1"))
            .getOrThrow()
        val reloaded = SyncConfigStore(dir).load().getOrThrow()
        assertEquals("https://cloud.test/dav/", reloaded.baseUrl)
        assertEquals("alice", reloaded.username)
        assertEquals("device-1", reloaded.deviceId)
        assertTrue(reloaded.isConfigured)
    }

    // 密码不能落进这个文件：它是明文 JSON，密码要走 Keystore。
    @Test
    fun passwordNeverStoredInPlainFile() {
        val dir = tempDir()
        SyncConfigStore(dir).save(SyncConfigStore.Config(baseUrl = "https://cloud.test/dav/", username = "alice")).getOrThrow()
        val text = File(dir, SyncConfigStore.FILE_NAME).readText()
        assertFalse("配置文件里不能出现密码字段", text.contains("password", ignoreCase = true))
    }

    // 损坏文件要报错，不能当成「未配置」——那会让用户以为配置丢了。
    @Test
    fun corruptFileReportsError() {
        val dir = tempDir()
        File(dir, SyncConfigStore.FILE_NAME).writeText("{ 不是对象 }")
        val store = SyncConfigStore(dir)
        assertTrue("损坏必须报错", store.load().isFailure)
    }

    @Test
    fun blankUrlIsNotConfigured() {
        val config = SyncConfigStore.Config(baseUrl = "   ")
        assertFalse(config.isConfigured)
    }
}