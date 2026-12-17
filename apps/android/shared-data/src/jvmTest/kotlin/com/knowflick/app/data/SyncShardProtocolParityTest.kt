package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 分片协议跨端对拍：期望值来自桌面 Go 引擎的实际输出。
 *
 * 分片名由内容决定（内容寻址），两端算出的名字或字节不同就互相看不见对方的分片。
 * 两类验证各自防一件事：
 *  - 分片体级：给定已编码 payload，整份字节与名字是否一致；
 *  - **实体级**：安卓能否从原始字段**自己编出**与桌面逐字节相同的 payload。
 *    第二类才是真缺口——第一类可以从桌面字节里切 payload，绕过了编码能力。
 */
class SyncShardProtocolParityTest {

    private fun raw(): String {
        val text = javaClass.getResource("/sync-shard-vectors.json")?.readText()
        assertTrue("分片协议向量夹具缺失：sync-shard-vectors.json", text != null)
        return text!!
    }

    private fun shardVectors(): List<SyncShardProtocol.ShardVector> {
        val parsed = SyncShardProtocol.parseShardVectors(raw())
        assertTrue("分片向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    private fun noteVectors(): List<SyncShardProtocol.NoteVector> {
        val parsed = SyncShardProtocol.parseNoteVectors(raw())
        assertTrue("实体向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    @Test
    fun encodedBytesMatchDesktop() {
        for (vector in shardVectors()) {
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
        for (vector in shardVectors()) {
            assertEquals(
                "向量「${vector.name}」的分片名与桌面不一致",
                vector.shardName,
                SyncShardProtocol.shardName(vector.body),
            )
        }
    }

    /** 安卓自己编码实体：这是「能不能独立产生分片」的核心。 */
    @Test
    fun noteEntityPayloadsMatchDesktop() {
        for (vector in noteVectors()) {
            val actual = SyncShardProtocol.encodeNote(vector.entity)
            assertEquals(
                "实体向量「${vector.name}」编出的 payload 与桌面不一致",
                String(vector.expectedPayload, Charsets.UTF_8),
                String(actual, Charsets.UTF_8),
            )
        }
    }

    private fun questionVectors(): List<SyncShardProtocol.QuestionVector> {
        val parsed = SyncShardProtocol.parseQuestionVectors(raw())
        assertTrue("题目向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    /** 安卓自己编题目 payload：这是「能不能把本机题目推给桌面」的核心。 */
    @Test
    fun questionEntityPayloadsMatchDesktop() {
        for (vector in questionVectors()) {
            val actual = SyncShardProtocol.encodeQuestion(vector.entity)
            assertEquals(
                "题目向量「${vector.name}」编出的 payload 与桌面不一致",
                String(vector.expectedPayload, Charsets.UTF_8),
                String(actual, Charsets.UTF_8),
            )
        }
    }

    private fun attemptVectors(): List<SyncShardProtocol.AttemptVector> {
        val parsed = SyncShardProtocol.parseAttemptVectors(raw())
        assertTrue("作答向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    /** 安卓自己编作答 payload：这是「能不能把本机作答推给桌面」的核心。 */
    @Test
    fun attemptEntityPayloadsMatchDesktop() {
        for (vector in attemptVectors()) {
            val actual = SyncShardProtocol.encodeAttempt(vector.entity)
            assertEquals(
                "作答向量「${vector.name}」编出的 payload 与桌面不一致",
                String(vector.expectedPayload, Charsets.UTF_8),
                String(actual, Charsets.UTF_8),
            )
        }
    }

    @Test
    fun parseShardNameRoundTrips() {
        for (vector in shardVectors()) {
            val parsed = SyncShardProtocol.parseShardName(vector.shardName)
            assertTrue("分片名应能解析：${vector.shardName}", parsed != null)
            assertEquals(vector.body.kind, parsed!!.kind)
            assertEquals(SyncShardProtocol.sanitizeShardSegment(vector.body.id), parsed.id)
            assertEquals(vector.body.revision, parsed.revision)
        }
    }

    @Test
    fun rejectsForeignNames() {
        assertEquals(null, SyncShardProtocol.parseShardName("other-tool-file.txt"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-r0"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-rx"))
        assertEquals(null, SyncShardProtocol.parseShardName("note-abc-r1.nothexdigest"))
    }
}