package com.knowflick.app.data

import java.security.MessageDigest
import java.util.Base64
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步判据的**安卓版**（P3-5.3）。
 *
 * 规则本体在桌面 Go 侧（`internal/library/sync_judgement.go` 的 `JudgeShard`），
 * 安卓不能调 Go 代码，两份实现必然漂移——所以这里不手写期望值，
 * 而是回放**桌面生成的黄金向量**（`sync-judgement-vectors.json`）。
 * 改了桌面规则 → 重新生成向量 → 本测试不跟着改就会红。
 *
 * 四步顺序（顺序是规则的一部分，不能重排）：
 *  1. 与「上次共同内容」精确匹配 → 本端已越过的那一版，跳过；
 *  2. 状态变更优先（删除/恢复）→ 直接应用；
 *  3. 远端内容在本端历史里出现过 → 共同祖先，跳过；
 *  4. 内容不同且基线吻合 → 应用；否则记冲突。
 */
object SyncJudgement {

    const val ACTION_SKIP = "skip"
    const val ACTION_APPLY = "apply"
    const val ACTION_CONFLICT = "conflict"

    /** 一次判定的输入。与桌面 ShardJudgementInput 一一对应。 */
    data class Input(
        val kind: String,
        val id: String,
        val revision: Long,
        val deletedAt: Long?,
        val base: String,
        /** 远端分片内容（原始字节，与桌面逐字节相同）。 */
        val payload: ByteArray,
        /** 本端上次共同内容的指纹。 */
        val baseline: String,
        /** 本端当前内容；null = 本端没有这篇。 */
        val localPayload: ByteArray?,
        val localDeleted: Boolean,
        val localSyncedRevision: Long?,
        /** 远端这份内容是否在本端历史里出现过。 */
        val historyHasContent: Boolean,
    )

    /** 一次判定的结果。 */
    data class Decision(val action: String, val reason: String)

    /** 内容指纹：与桌面 shardDigest 同一算法（SHA-256 十六进制小写）。 */
    fun digest(data: ByteArray): String {
        val sum = MessageDigest.getInstance("SHA-256").digest(data)
        val out = StringBuilder(sum.size * 2)
        for (b in sum) {
            val v = b.toInt() and 0xff
            out.append("0123456789abcdef"[v ushr 4])
            out.append("0123456789abcdef"[v and 0x0f])
        }
        return out.toString()
    }

    /** 判据本体。 */
    fun judge(input: Input): Decision {
        val local = input.localPayload
        val payload = input.payload
        // 第 1 步：基线精确匹配。
        if (local != null && local.isNotEmpty() && input.baseline.isNotEmpty() &&
            input.baseline == digest(payload) && !local.contentEquals(payload)) {
            return Decision(ACTION_SKIP, "与上次共同内容一致，本端已越过这一版")
        }
        val remoteDeleted = input.deletedAt != null
        // 第 2 步：状态变更优先。
        val stateChanged = remoteDeleted != input.localDeleted
        if (stateChanged && (input.localSyncedRevision == null || input.revision > input.localSyncedRevision)) {
            return Decision(ACTION_APPLY, "远端是状态变更（删除或恢复），优先应用")
        }
        // 第 3 步：内容在本端历史里出现过。
        if (input.deletedAt == null && input.historyHasContent) {
            return Decision(ACTION_SKIP, "远端这一版的内容本端写过，已越过")
        }
        // 第 4 步：内容比对与冲突。
        if (local != null && local.contentEquals(payload)) {
            return Decision(ACTION_SKIP, "本端已经是这份内容")
        }
        if (local == null || input.base == digest(local)) {
            return Decision(ACTION_APPLY, "基于同一基线的独立改动，应用")
        }
        return Decision(ACTION_CONFLICT, "与本端内容分叉且基线不符，记为冲突待人工合并")
    }

    /** 一条黄金向量。 */
    data class Vector(
        val name: String,
        val input: Input,
        val expectAction: String,
        val expectReason: String,
    )

    /** 解析桌面生成的黄金向量夹具。 */
    fun parseVectors(json: String): List<Vector> {
        val root = Json.parseToJsonElement(json)
        val list = root as? JsonArray ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            val input = obj["input"]!!.jsonObject
            val expect = obj["expect"]!!.jsonObject
            Vector(
                name = obj["name"]!!.jsonPrimitive.content,
                input = Input(
                    kind = input["kind"]!!.jsonPrimitive.content,
                    id = input["id"]!!.jsonPrimitive.content,
                    revision = input["revision"]!!.jsonPrimitive.content.toLong(),
                    deletedAt = input["deletedAt"].longOrNull(),
                    base = input["base"]?.jsonPrimitive?.content ?: "",
                    payload = input["payload"].bytesOrEmpty(),
                    baseline = input["baseline"]?.jsonPrimitive?.content ?: "",
                    localPayload = input["localPayload"].bytesOrNull(),
                    localDeleted = input["localDeleted"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                    localSyncedRevision = input["localSyncedRevision"].longOrNull(),
                    historyHasContent = input["historyHasContent"]?.jsonPrimitive?.content?.toBoolean() ?: false,
                ),
                expectAction = expect["action"]!!.jsonPrimitive.content,
                expectReason = expect["reason"]!!.jsonPrimitive.content,
            )
        }
    }

    private fun JsonElement?.longOrNull(): Long? {
        if (this == null || this.toString() == "null") return null
        return this.jsonPrimitive.content.toLong()
    }

    /** 夹具里内容按 base64 存——两端算指纹必须是同一串字节。 */
    private fun JsonElement?.bytesOrNull(): ByteArray? {
        if (this == null || this.toString() == "null") return null
        return Base64.getDecoder().decode(this.jsonPrimitive.content)
    }

    private fun JsonElement?.bytesOrEmpty(): ByteArray = bytesOrNull() ?: ByteArray(0)
}