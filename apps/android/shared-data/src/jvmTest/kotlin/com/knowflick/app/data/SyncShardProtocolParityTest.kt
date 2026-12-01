package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 分片协议跨端对拍：期望值来自桌面 Go 引擎的实际输出。
 *
 * 分片名由内容决定（内容寻址），两端算出的名字或字节不同就互相看不见对方的分片——
 * 所以这里逐字节比对。
 */
class SyncShardProtocolParityTest {

    private fun vectors(): List<SyncShardProtocol.ShardVector> {
        val raw = javaClass.getResource("/sync-shard-vectors.json")?.readText()
        assertTrue("分片协议向量夹具缺失：sync-shard-vectors.json", raw != null)
        val parsed = SyncShardProtocol.parseShardVectors(raw!!)
        assertTrue("分片协议向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    @Test
    fun encodedBytesMatchDesktop() {
        for (vector in vectors()) {
            val actual = SyncShardProtocol.encode(vector.body)
            assertEquals(
                "向量「${vector.name}」的分片字节与桌面不一致",
                String(vector.bytes, Charsets.UTF_8),
                String(actual, Charsets.UTF_8),
            )
        }
    }

    @Test
    fun shardNamesMatchDesktop() {
        for (vector in vectors()) {
            val actual = SyncShardProtocol.shardName(vector.body)
            assertEquals(
                "向量「${vector.name}」的分片名与桌面不一致",
                vector.shardName,
                actual,
            )
        }
    }

    // 解析必须与桌面对称：桌面能解析的名字，安卓也要能解析出同样的三段。
    @Test
    fun parseShardNameRoundTrips() {
        for (vector in vectors()) {
            val parsed = SyncShardProtocol.parseShardName(vector.shardName)
            assertTrue("分片名应能解析：${vector.shardName}", parsed != null)
            assertEquals(vector.body.kind, parsed!!.kind)
            assertEquals(SyncShardProtocol.sanitizeShardSegment(vector.body.id), parsed.id)
            assertEquals(vector.body.revision, parsed.revision)
        }
    }

    // 杂项文件不该让同步整体失败。
    @Test
    fun rejectsForeignNames() {
        assertEquals(null, SyncShardProtocol.parseShardName("other-tool-file.txt"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-r0"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-rx"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-r1.nothexdigest"))
    }
}