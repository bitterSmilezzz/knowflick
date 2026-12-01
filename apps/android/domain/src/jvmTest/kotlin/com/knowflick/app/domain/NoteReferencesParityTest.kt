package com.knowflick.app.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 引用解析的跨端对拍。**期望值取自 TS 的真实输出**（apps/workbench 的 __refs_dump 用例）。
 *
 * 上一版安卓按 `[[noteId#blockId]]` 解析，桌面根本不产出那套语法——对真实导出数据
 * 一条都认不出，而自测全绿。这组用例守的就是「认得出桌面真正写下的东西」。
 */
class NoteReferencesParityTest {
    /** 由 TS 的 noteReferenceLine + blockReferenceLine 生成的真实正文。 */
    private val doc = listOf(
        "> 《源笔记》：这是原来的结论。 第二段。",
        "> [回原件](knowflick://note/note-src?fp=e-16wqzwn)",
        "> 《源笔记》：这是原来的结论",
        "> [回原件](knowflick://note/note-src?bfp=d-mkmptn)",
    ).joinToString("\n")

    @Test
    fun parsesDesktopReferenceBlocks() {
        val refs = NoteReferences.extract(doc)
        assertEquals(2, refs.size, "桌面写的两行式引用应各成一条")
        val first = refs[0]
        assertEquals("note-src", first.noteId)
        assertEquals("源笔记", first.title)
        assertEquals("这是原来的结论。 第二段。", first.excerpt)
        assertEquals(ReferenceKind.NOTE, first.kind)
        assertEquals("e-16wqzwn", first.fingerprint)
        assertNull(first.blockFingerprint)
        // 块引用：带 bfp，没有 fp。
        val second = refs[1]
        assertEquals("d-mkmptn", second.blockFingerprint)
        assertNull(second.fingerprint)
        assertEquals("这是原来的结论", second.excerpt)
    }

    /** 素材引用走同一套 URI，靠 scheme 区分——不能都当笔记。 */
    @Test
    fun distinguishesMaterialReferences() {
        val refs = NoteReferences.extract("> 《素材》：一段摘录\n> [回原件](knowflick://material/mat-1?fp=x-1)")
        assertEquals(1, refs.size)
        assertEquals(ReferenceKind.MATERIAL, refs[0].kind)
        assertEquals("mat-1", refs[0].noteId)
    }

    /** 嵌入标记来自 bfp + embed=1，两者缺一不算嵌入（与桌面同口径）。 */
    @Test
    fun embedNeedsBothBlockFingerprintAndFlag() {
        val withBoth = NoteReferences.extract("> 《源》：摘录\n> [回原件](knowflick://note/n1?bfp=b-1&embed=1)")
        assertTrue(withBoth.single().embed)
        val withoutFlag = NoteReferences.extract("> 《源》：摘录\n> [回原件](knowflick://note/n1?bfp=b-1)")
        assertTrue(!withoutFlag.single().embed)
    }

    /**
     * 自造语法不再被接受：这是上一轮的错误契约，留着会让人以为两种语法都支持。
     * 但它也不该误伤——正文里出现双方括号只是普通文字，不是引用。
     */
    @Test
    fun ignoresLegacyBracketSyntax() {
        assertEquals(0, NoteReferences.extract("见 [[n2#b7]] 与 ![[n3#b9]]").size)
    }

    /** 只有引用行没有原件行不算引用（桌面同口径），否则半截内容会被当成可跳转的引用。 */
    @Test
    fun requiresLinkLine() {
        assertEquals(0, NoteReferences.extract("> 《源》：摘录但没有回原件").size)
    }
}