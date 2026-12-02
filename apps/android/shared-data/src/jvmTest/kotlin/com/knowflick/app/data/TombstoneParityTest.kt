package com.knowflick.app.data

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

/**
 * 删除态处置的跨端对拍：期望值来自桌面 `ResolveTombstone` 的实际输出。
 *
 * 为什么这块必须有对拍：写错时两端都不报错——
 * 只是删除静默失效（另一端把删除当成普通编辑），或者普通编辑把墓碑抹掉。
 * 本轮修的正是后者：`touch` 用 `deletedAt=null` 兼表「保留」与「清空」两种相反含义。
 */
class TombstoneParityTest {

    private fun raw(): String {
        val text = javaClass.getResource("/sync-tombstone-vectors.json")?.readText()
        assertNotNull(text, "删除态向量夹具缺失：sync-tombstone-vectors.json")
        return text
    }

    private fun vectors(): List<SyncStateStore.TombstoneVector> {
        val root = Json.parseToJsonElement(raw()) as? JsonArray
        assertNotNull(root, "删除态向量夹具应是数组")
        val parsed = root.map { element ->
            val obj = element.jsonObject
            SyncStateStore.TombstoneVector(
                name = obj["name"]!!.jsonPrimitive.content,
                mode = obj["mode"]!!.jsonPrimitive.content,
                setValue = obj["setValue"]!!.jsonPrimitive.content.toLong(),
                currentValid = obj["currentValid"]!!.jsonPrimitive.content.toBoolean(),
                current = obj["current"]!!.jsonPrimitive.content.toLong(),
                expectValid = obj["expectValid"]!!.jsonPrimitive.content.toBoolean(),
                expect = obj["expect"]!!.jsonPrimitive.content.toLong(),
            )
        }
        assertTrue(parsed.isNotEmpty(), "删除态向量不应为空")
        return parsed
    }

    @Test
    fun resolveMatchesDesktop() {
        for (vector in vectors()) {
            val expected = if (vector.expectValid) vector.expect else null
            assertEquals(
                expected,
                vector.actual(),
                "向量「${vector.name}」算出的删除态与桌面不一致",
            )
        }
    }

    /**
     * 普通编辑必须保留墓碑——单独钉一条，不依赖夹具里恰好有这条。
     *
     * 这是本轮真踩过的缺陷：编辑回收站里的笔记把墓碑抹掉，删除从此传不出去。
     */
    @Test
    fun keepPreservesExistingTombstone() {
        assertEquals(
            200L,
            SyncStateStore.TombstoneUpdate.KEEP.resolve(200L),
            "普通编辑（KEEP）必须保留现有墓碑",
        )
    }

    /** 恢复必须明确清空，且 KEEP 与 CLEAR 在「有墓碑」时必须给出不同结果。 */
    @Test
    fun clearIsDistinctFromKeep() {
        assertEquals(null, SyncStateStore.TombstoneUpdate.CLEAR.resolve(200L), "CLEAR 要清空")
        assertEquals(
            200L,
            SyncStateStore.TombstoneUpdate.KEEP.resolve(200L),
            "KEEP 与 CLEAR 必须有区别，否则编辑会重演「抹掉墓碑」",
        )
    }
}
