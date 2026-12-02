package com.knowflick.app.data

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

/**
 * 拉取顺序跨端对拍：期望值来自桌面 `OrderShardNamesForPull` 的实际输出。
 *
 * 为什么流程语义也要对拍：字节层早有黄金向量（分片体、payload），
 * 但**排序、删除态处置、冲突分类**这些流程规则一直只靠人读两遍代码，
 * 结果是「一边做对了、另一边写错了」也没人发现——
 * 安卓的排序就曾写成「先按分片名、再按修订号」，二级永远轮不到，
 * 两位数修订号下把 r10 排到 r9 前面。
 */
class ShardOrderingParityTest {

    private fun raw(): String {
        val text = javaClass.getResource("/sync-shard-order-vectors.json")?.readText()
        assertNotNull(text, "排序向量夹具缺失：sync-shard-order-vectors.json")
        return text
    }

    private fun vectors(): List<ShardOrdering.Vector> {
        val parsed = ShardOrdering.parseVectors(raw())
        assertTrue(parsed.isNotEmpty(), "排序向量不应为空")
        return parsed
    }

    @Test
    fun orderMatchesDesktop() {
        for (vector in vectors()) {
            assertEquals(
                vector.expect,
                ShardOrdering.order(vector.input),
                "向量「${vector.name}」的排序与桌面不一致",
            )
        }
    }

    /**
     * 两位数修订号必须按数值排——这是本层存在的**唯一理由**。
     *
     * 单独再钉一条而不只依赖夹具：夹具是桌面生成的，万一哪天没人重跑导出器，
     * 这条也能独立守住「字典序会颠倒 r9/r10」这件事。
     */
    @Test
    fun twoDigitRevisionIsNumericNotLexicographic() {
        val digest = "0".repeat(64)
        val names = listOf(10L, 9L, 11L).map { "note-n1-r$it.$digest" }
        val ordered = ShardOrdering.order(names)
        assertEquals(
            listOf("note-n1-r9.$digest", "note-n1-r10.$digest", "note-n1-r11.$digest"),
            ordered,
            "两位数修订号必须按数值排，不能按字典序（r10 会跑到 r9 前面）",
        )
    }

    /** 解析不出来的排在最前：它们只会被跳过，不该插进有效分片之间。 */
    @Test
    fun unparseableNamesComeFirst() {
        val digest = "0".repeat(64)
        val ordered = ShardOrdering.order(listOf("note-n1-r1.$digest", "other-tool-file.txt"))
        assertEquals("other-tool-file.txt", ordered.first(), "解析不出来的应排在最前")
    }
}
