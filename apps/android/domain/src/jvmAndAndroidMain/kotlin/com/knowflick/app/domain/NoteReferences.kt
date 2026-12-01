package com.knowflick.app.domain

/**
 * 笔记引用的**真实**格式（对齐桌面的 noteReference.ts 与 blockReference.ts）。
 *
 * 上一版安卓按 `[[noteId#blockId]]` 解析——那套语法**桌面端根本不产出**。
 * 桌面产出的是两行引用块：
 *
 *     > 《源笔记标题》：被引用的片段……
 *     > [回原件](knowflick://note/<id>?fp=<内容指纹>【&bfp=<块指纹>&embed=1】)
 *
 * 照自造语法解析的结果是：对真实导出数据一条都认不出来，而自测全绿——
 * 这正是「用假对端测协议」那类错误的另一面。
 */
data class NoteReference(
    val noteId: String,
    /** 引用时的源标题快照。 */
    val title: String,
    /** 被引用的片段（引用当时的摘录）。 */
    val excerpt: String,
    /** 素材引用与笔记引用走同一套 URI，靠 scheme 区分。 */
    val kind: ReferenceKind,
    /** 引用当时源内容的内容指纹（`fp`），用于判断源是否改过。 */
    val fingerprint: String?,
    /** 块引用才有：引用当时那一块的块指纹（`bfp`）。 */
    val blockFingerprint: String?,
    /** 块引用才有：是否以嵌入方式显示（`embed=1`）。 */
    val embed: Boolean,
)

enum class ReferenceKind { NOTE, MATERIAL }

object NoteReferences {
    private const val NOTE_SCHEME = "knowflick://note/"
    private const val MATERIAL_SCHEME = "knowflick://material/"
    private const val MAX_EXCERPT = 160

    // 引用块的第一行：> 《标题》：摘录
    private val quoteLine = Regex("^>\\s*《(.+?)》：(.*)$")
    // 第二行：> [回原件](uri)
    private val linkLine = Regex("^>\\s*\\[回原件]\\((.*)\\)$" , )

    /**
     * 从正文抽出全部引用（顺序与正文一致）。
     *
     * 对齐桌面 extractNoteReferences：逐行扫，命中「引用行 + 紧跟的原件行」才算一条。
     * 只认一行 `>` 而没有链接的，不是引用——桌面也不会把它当引用。
     */
    fun extract(bodyMd: String): List<NoteReference> {
        val lines = bodyMd.split("\r\n", "\n", "\r")
        val out = ArrayList<NoteReference>()
        var i = 0
        while (i < lines.size) {
            val parsed = readAt(lines, i)
            if (parsed == null) {
                i++
                continue
            }
            out.add(parsed.reference)
            i = parsed.linkLine + 1
        }
        return out
    }

    private data class Found(val reference: NoteReference, val linkLine: Int)

    private fun readAt(lines: List<String>, start: Int): Found? {
        val quote = quoteLine.find(lines.getOrNull(start)?.trim() ?: "") ?: return null
        // 链接行必须在引用行之后 1～2 行内（桌面允许中间隔一行普通 > 行）。
        var i = start + 1
        while (i < lines.size && i <= start + 2) {
            val line = lines[i].trim()
            if (!line.startsWith(">")) break
            val link = linkLine.find(line)
            if (link != null) {
                val parsed = parseUri(link.groupValues[1]) ?: return null
                // 块引用的链接必须紧贴引用行（桌面同口径）：bfp 存在时要求 i == start + 1。
                if (parsed.blockFingerprint != null && i != start + 1) return null
                return Found(
                    NoteReference(
                        noteId = parsed.id,
                        title = quote.groupValues[1],
                        excerpt = quote.groupValues[2].trim(),
                        kind = parsed.kind,
                        fingerprint = parsed.fingerprint,
                        blockFingerprint = parsed.blockFingerprint,
                        embed = parsed.embed,
                    ),
                    i,
                )
            }
            i++
        }
        return null
    }

    internal data class UriParts(
        val id: String,
        val kind: ReferenceKind,
        val fingerprint: String?,
        val blockFingerprint: String?,
        val embed: Boolean,
    )

    /** 解析 knowflick:// 内部 URI（对齐桌面 parseReferenceUri）。给用例直接验 URI 口径。 */
    internal fun parseUri(uri: String): UriParts? {
        val queryAt = uri.indexOf("?")
        val raw = if (queryAt == -1) uri else uri.substring(0, queryAt)
        val queryText = if (queryAt == -1) "" else uri.substring(queryAt + 1)
        val params = parseQuery(queryText)
        val fp = params["fp"]?.trim()?.takeIf { it.isNotEmpty() }
        val scheme = when {
            raw.startsWith(NOTE_SCHEME) -> ReferenceKind.NOTE
            raw.startsWith(MATERIAL_SCHEME) -> ReferenceKind.MATERIAL
            else -> return null
        }
        val id = raw.removePrefix(if (scheme == ReferenceKind.NOTE) NOTE_SCHEME else MATERIAL_SCHEME)
        if (id.isEmpty()) return null
        val bfp = params["bfp"]
        // 与桌面一致：只有带 bfp 的笔记引用才可能是嵌入。
        val embed = scheme == ReferenceKind.NOTE && bfp != null && params["embed"] == "1"
        return UriParts(id, scheme, fp, bfp, embed)
    }

    /** 最小化的 query 解析：只处理 k=v，不做完整 URL 解码（URI 里只放 id 与十六进制指纹）。 */
    private fun parseQuery(text: String): Map<String, String> {
        if (text.isEmpty()) return emptyMap()
        val out = LinkedHashMap<String, String>()
        for (part in text.split("&")) {
            if (part.isEmpty()) continue
            val eq = part.indexOf("=")
            if (eq == -1) {
                out[part] = ""
            } else {
                out[part.substring(0, eq)] = part.substring(eq + 1)
            }
        }
        return out
    }
}