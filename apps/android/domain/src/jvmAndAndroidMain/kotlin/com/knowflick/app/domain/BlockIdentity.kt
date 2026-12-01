package com.knowflick.app.domain

/**
 * 块身份（P1-4 的桌面实现是 blockIdentity.ts）。**必须与 TS 逐字节一致**。
 *
 * 为什么要在 Kotlin 重新实现：桌面生成的块引用 URI 里带 `bfp=<块指纹>`，
 * 安卓要判断「这条引用还指向原来那块吗」，就得算出同一个指纹。
 * 口径不一致时，引用会指向一个「两端都算得出来但彼此不等」的假身份，
 * 表现是「所有块引用在安卓上都显示为失效」。
 *
 * 切分规则（对齐 TS，改一边必须同步另一边并跑跨端夹具）：
 * - 标题行强制断开，合并小段时不得跨标题；
 * - 空行分段；
 * - 累积到 900 字符成块；单段超过 1200 字符按 900 硬切；
 * - charStart/charEnd 按 Unicode 码点计。
 */
object BlockIdentity {
    const val TARGET_CHUNK_CHARS = 900
    const val HARD_LIMIT_CHARS = 1200
    /** 判「改写」还是「删除」的覆盖率阈值（与 TS 的 REBIND_MIN_SCORE 一致）。 */
    const val REBIND_MIN_SCORE = 0.5
    const val MAX_REBIND_CANDIDATES = 3

    data class Slice(val index: Int, val content: String, val charStart: Int, val charEnd: Int)

    /** 码点数（与 TS 的 [...text].length 同口径）。 */
    fun runeLength(text: String): Int = text.codePointCount(0, text.length)

    private fun isHeading(text: String): Boolean = text.trimStart().startsWith("#")

    private data class Paragraph(val start: Int, val text: String, val heading: Boolean)

    private fun splitInclusiveLines(body: String): List<String> {
        val out = ArrayList<String>()
        var start = 0
        for (i in body.indices) {
            if (body[i] == '\n') {
                out.add(body.substring(start, i + 1))
                start = i + 1
            }
        }
        if (start < body.length) out.add(body.substring(start))
        return out
    }

    private fun splitParagraphs(body: String): List<Paragraph> {
        val paragraphs = ArrayList<Paragraph>()
        var current = StringBuilder()
        var currentStart = 0
        var offset = 0
        for (line in splitInclusiveLines(body)) {
            val trimmed = line.trim()
            if ((trimmed.startsWith("#") || trimmed.isEmpty()) && current.toString().trim().isNotEmpty()) {
                paragraphs.add(Paragraph(currentStart, current.toString(), isHeading(current.toString())))
                current = StringBuilder()
                currentStart = offset
            }
            if (current.isEmpty()) currentStart = offset
            current.append(line)
            offset += runeLength(line)
        }
        if (current.toString().trim().isNotEmpty()) {
            paragraphs.add(Paragraph(currentStart, current.toString(), isHeading(current.toString())))
        }
        return paragraphs
    }

    /** 与 TS 的 `[...text].slice(start, end).join("")` 同口径：按码点切。 */
    private fun sliceCodepoints(text: String, start: Int, end: Int): String {
        val begin = codepointToIndex(text, start)
        val finish = codepointToIndex(text, end)
        return text.substring(begin, finish)
    }

    /** 码点偏移 → UTF-16 索引（emoji 占两个单元，直接混用会截错位）。 */
    fun codepointToIndex(text: String, offset: Int): Int {
        if (offset <= 0) return 0
        var index = 0
        var count = 0
        while (index < text.length && count < offset) {
            val code = text.codePointAt(index)
            index += if (code > 0xffff) 2 else 1
            count++
        }
        return index
    }

    fun sliceBlocks(body: String): List<Slice> {
        if (body.trim().isEmpty()) return emptyList()
        val chunks = ArrayList<Slice>()
        val buffer = StringBuilder()
        var bufferStart = 0
        fun flush() {
            if (buffer.toString().trim().isEmpty()) {
                buffer.setLength(0)
                return
            }
            val content = buffer.toString().replace(Regex("[ \\t\\n\\r\\u000b\\u000c]+$"), "")
            chunks.add(Slice(chunks.size, content, bufferStart, bufferStart + runeLength(buffer.toString())))
            buffer.setLength(0)
        }
        for (para in splitParagraphs(body)) {
            val paraChars = runeLength(para.text)
            if (para.heading && buffer.toString().trim().isNotEmpty()) {
                flush()
                bufferStart = para.start
            }
            if (paraChars >= HARD_LIMIT_CHARS) {
                flush()
                var pos = 0
                while (pos < paraChars) {
                    val take = minOf(TARGET_CHUNK_CHARS, paraChars - pos)
                    val piece = sliceCodepoints(para.text, pos, pos + take)
                    chunks.add(Slice(chunks.size, piece.trim(), para.start + pos, para.start + pos + take))
                    pos += take
                }
                bufferStart = para.start + paraChars
                continue
            }
            if (buffer.isNotEmpty() && runeLength(buffer.toString()) + paraChars > TARGET_CHUNK_CHARS) {
                flush()
                bufferStart = para.start
            }
            if (buffer.isEmpty()) bufferStart = para.start
            buffer.append(para.text)
        }
        flush()
        return chunks
    }

    /** 归一化：CRLF → LF、去首尾空白、内部空白压成单个空格。 */
    fun normalizeBlockText(content: String): String =
        content.replace("\r\n", "\n").trim().replace(Regex("\\s+"), " ")

    /**
     * 内容指纹（与 TS 的 contentHashOf 逐字节一致）：FNV-1a 32 位，
     * 输出 `长度36进制-哈希36进制`。**不是密码学哈希**，只用于同一性判断。
     */
    fun contentHash(text: String): String {
        val normalized = text.replace("\r\n", "\n").trim()
        if (normalized.isEmpty()) return ""
        var hash = 0x811c9dc5.toInt()
        for (i in normalized.indices) {
            hash = hash xor normalized[i].code
            hash = (hash + (hash shl 1) + (hash shl 4) + (hash shl 7) + (hash shl 8) + (hash shl 24)).toInt()
        }
        return base36(normalized.length.toLong()) + "-" + base36(hash.toLong() and 0xFFFFFFFFL)
    }

    /** 块指纹：归一化文本的哈希取前 16 位（与 TS 的 slice(0, 16) 一致）。 */
    fun blockFingerprint(content: String): String = contentHash(normalizeBlockText(content)).take(16)

    private fun base36(value: Long): String {
        if (value == 0L) return "0"
        val digits = "0123456789abcdefghijklmnopqrstuvwxyz"
        var rest = value
        val out = StringBuilder()
        while (rest > 0) {
            out.insert(0, digits[(rest % 36).toInt()])
            rest /= 36
        }
        return out.toString()
    }

    /** 摘录在某块里的覆盖率（bigram 命中比例），与 TS 的 excerptCoverage 同口径。 */
    fun excerptCoverage(excerpt: String, blockText: String): Double {
        val needle = bigrams(excerpt)
        if (needle.isEmpty()) return 0.0
        val hay = bigrams(blockText)
        val hit = needle.count { hay.contains(it) }
        return hit.toDouble() / needle.size
    }

    private fun bigrams(text: String): Set<String> {
        val chars = normalizeBlockText(text).map { it.code }
        if (chars.isEmpty()) return emptySet()
        if (chars.size == 1) return setOf(chars[0].toString())
        val out = LinkedHashSet<String>()
        for (i in 0 until chars.size - 1) out.add(chars[i].toString() + "|" + chars[i + 1].toString())
        return out
    }
}