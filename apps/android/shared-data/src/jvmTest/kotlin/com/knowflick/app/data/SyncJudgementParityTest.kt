package com.knowflick.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 跨端判据对拍：期望值来自**桌面 Go 引擎的实际输出**，不是手写。
 *
 * 与 [NoteEditingParityTest] 同一套路：安卓不调 Go 代码，两份实现必然漂移，
 * 所以用桌面生成的黄金向量把安卓这份钉住。
 * 改了桌面规则 → 重新生成向量 → 本测试不跟着改就会红。
 */
class SyncJudgementParityTest {

    private fun vectors(): List<SyncJudgement.Vector> {
        val raw = javaClass.getResource("/sync-judgement-vectors.json")?.readText()
        assertTrue("黄金向量夹具缺失：sync-judgement-vectors.json", raw != null)
        val parsed = SyncJudgement.parseVectors(raw!!)
        assertTrue("黄金向量不应为空", parsed.isNotEmpty())
        return parsed
    }

    @Test
    fun androidJudgementMatchesDesktopVectors() {
        for (vector in vectors()) {
            val actual = SyncJudgement.judge(vector.input)
            assertEquals(
                "向量「${vector.name}」的动作与桌面不一致",
                vector.expectAction,
                actual.action,
            )
            assertEquals(
                "向量「${vector.name}」的原因文案与桌面不一致",
                vector.expectReason,
                actual.reason,
            )
        }
    }

    // 指纹算法必须与桌面 shardDigest 逐字节一致：基线匹配全靠它。
    @Test
    fun digestMatchesDesktopSha256() {
        // 桌面 shardDigest("") = e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
        assertEquals(
            "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
            SyncJudgement.digest(ByteArray(0)),
        )
        // 桌面 shardDigest("abc") = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
        assertEquals(
            "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
            SyncJudgement.digest("abc".toByteArray(Charsets.UTF_8)),
        )
    }

    // 夹具本身也要可信：不能是空壳。
    @Test
    fun vectorsCoverEveryBranch() {
        val actions = vectors().map { it.expectAction }.toSet()
        assertEquals(
            "黄金向量应覆盖四种同步动作",
            setOf(
                SyncJudgement.ACTION_SKIP,
                SyncJudgement.ACTION_ACKNOWLEDGE,
                SyncJudgement.ACTION_APPLY,
                SyncJudgement.ACTION_CONFLICT,
            ),
            actions,
        )
    }
}