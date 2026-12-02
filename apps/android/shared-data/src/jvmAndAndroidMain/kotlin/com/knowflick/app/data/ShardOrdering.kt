package com.knowflick.app.data

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 拉取顺序规则（P3-5.3），与桌面 `ShardNameLess` 同一套。
 *
 * 规则：kind 升序 → 实体 id 升序 → 修订号**数值**升序；
 * 解析不出来的名字排在前面（它们只会被跳过）。
 *
 * 为什么单独抽出来：`SyncEngine.pull` 原先写的是
 * `compareBy({ it.name }, { 修订号 })`——先按**分片名**排，
 * 而同一实体的分片名必然各不相同（`…-r9.<摘要>` 与 `…-r10.<摘要>`），
 * 二级「按修订号」永远轮不到。字典序把 `r10` 排到 `r9` 前面，
 * 旧版就会被当成与本端分叉的旧版，**白记一条假冲突**；情况更糟时等于回滚。
 *
 * 规则本体在桌面（Go）侧写一份，这里复刻并用黄金向量
 *（`sync-shard-order-vectors.json`）回放钉住——与 [SyncJudgement] 同一套路。
 */
object ShardOrdering {

    /** 按拉取顺序排列分片名。 */
    fun order(names: List<String>): List<String> = names.sortedWith(::compare)

    /**
     * 比较两个分片名的处理先后。
     *
     * 不能直接返回 `compareValuesBy` 的整数——解析失败要用「排在前面」，
     * 而「谁排前面」不是字典序能表达的，所以显式写三段。
     */
    private fun compare(a: String, b: String): Int {
        val pa = SyncShardProtocol.parseShardName(a)
        val pb = SyncShardProtocol.parseShardName(b)
        // 解析不出来的排在前面：它们只会被跳过，不该影响有效分片的先后。
        if (pa == null || pb == null) {
            return when {
                pa == null && pb == null -> 0
                pa == null -> -1
                else -> 1
            }
        }
        if (pa.kind != pb.kind) return pa.kind.compareTo(pb.kind)
        if (pa.id != pb.id) return pa.id.compareTo(pb.id)
        return pa.revision.compareTo(pb.revision)
    }

    /** 一条排序向量：给乱序的分片名，核对排出来的顺序。 */
    data class Vector(val name: String, val input: List<String>, val expect: List<String>)

    /** 解析桌面生成的排序向量夹具。 */
    fun parseVectors(json: String): List<Vector> {
        val root = Json.parseToJsonElement(json) as? JsonArray ?: return emptyList()
        return root.map { element ->
            val obj = element.jsonObject
            Vector(
                name = obj["name"]!!.jsonPrimitive.content,
                input = (obj["input"] as JsonArray).map { it.jsonPrimitive.content },
                expect = (obj["expect"] as JsonArray).map { it.jsonPrimitive.content },
            )
        }
    }
}
