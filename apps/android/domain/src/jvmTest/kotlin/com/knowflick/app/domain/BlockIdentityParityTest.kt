package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals

/**
 * 跨端对拍：Kotlin 的块身份必须与 TS 的 blockIdentity.ts **逐字节一致**。
 *
 * 期望值不是手写的，是**用 TS 实现跑出来再抄进来的**：
 * 在 apps/workbench 里跑 src/domain/__parity_dump.test.ts，它把
 * blockFingerprint/normalizeBlockText 的真实输出写到 /tmp/kf-parity.json。
 *
 * 为什么必须这样：块引用 URI 里带 bfp=<块指纹>，两端算不出同一个值时，
 * 所有块引用在安卓上都会显示为「失效」——而且查不出来，因为每端自测都是绿的。
 * 手写期望值只能证明我抄得像我自己的想法。
 */
class BlockIdentityParityTest {
    /** 由 TS 的 blockFingerprint 生成，勿手改；改口径要重跑 TS 侧并同步更新。 */
    private val fingerprints = mapOf(
        "稳定文本" to "4-19ke4o3",
        "结论：采用分阶段上线" to "a-hnurzj",
        "  结论    采用   分阶段上线  " to "b-x5nr7",
        "行一\r\n行二" to "5-1w0pdtv",
        "中文段落一\n\n中文段落二" to "b-j9ndp7",
        "# 标题\n\n正文段落" to "9-6bjjlz",
        "😀 emoji 与中文混排" to "e-4q0ti9",
        "短" to "1-t001rs",
    )

    /** 由 TS 的 normalizeBlockText 生成。 */
    private val normalized = mapOf(
        "稳定文本" to "稳定文本",
        "  结论    采用   分阶段上线  " to "结论 采用 分阶段上线",
        "行一\r\n行二" to "行一 行二",
    )

    @Test
    fun fingerprintsMatchTypeScript() {
        for ((text, expected) in fingerprints) {
            assertEquals(expected, BlockIdentity.blockFingerprint(text), "块指纹与 TS 不一致：$text")
        }
    }

    @Test
    fun normalizedTextMatchesTypeScript() {
        for ((text, expected) in normalized) {
            assertEquals(expected, BlockIdentity.normalizeBlockText(text), "归一化与 TS 不一致：$text")
        }
    }

    /** 归一化后同指纹：多敲空格不该让引用失效；改字必须变。 */
    @Test
    fun normalizationKeepsFingerprintStableAcrossWhitespace() {
        assertEquals(
            BlockIdentity.blockFingerprint("结论 采用 分阶段上线"),
            BlockIdentity.blockFingerprint("  结论    采用   分阶段上线  "),
        )
        assertNotEquals(
            BlockIdentity.blockFingerprint("结论：采用分阶段上线"),
            BlockIdentity.blockFingerprint("结论：采用分阶段上线。"),
        )
    }

    /**
     * 切分形状与 TS 一致。期望值取自 TS 的真实输出（见类注释），**不是**凭规则推导的。
     *
     * 我第一版按「标题行强制断开」写成 2 块，TS 实际给 1 块——规则其实是
     * 「合并小段时不得跨标题」，标题后接空行并不会自动成块。
     * 凭字面理解写期望值，对拍就失去意义了。
     */
    @Test
    fun slicesMatchTypeScriptShape() {
        val heading = BlockIdentity.sliceBlocks("# 标题\n\n正文段落")
        assertEquals(1, heading.size, "TS 实际输出是 1 块")
        assertEquals(10, heading[0].charEnd, "TS 实际 charEnd 是 10 个码点")
        val emoji = BlockIdentity.sliceBlocks("😀 emoji 与中文混排")
        assertEquals(1, emoji.size)
        // charEnd 按码点计：13 个码点，而 UTF-16 长度是 14（😀 占两个单元）。
        assertEquals(13, emoji[0].charEnd, "charEnd 按码点计（TS 实际值）")
        assertEquals(14, "😀 emoji 与中文混排".length, "UTF-16 长度比码点多 1")
    }
}