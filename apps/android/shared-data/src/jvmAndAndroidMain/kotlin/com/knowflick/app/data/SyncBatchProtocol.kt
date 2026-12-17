package com.knowflick.app.data

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipInputStream
import java.util.zip.ZipOutputStream
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步 v2 批量分片与媒体 blob 清单纯逻辑（WP-09 / D-01 跨端契约对齐）。
 *
 * 目标是与桌面 `internal/syncbatch` 保持同一校验口径：
 *  - 批量包是 zip（`manifest.json` + `shards/<name>`），条目名白名单、SHA-256 与大小校验；
 *  - 媒体清单按 SHA-256 排序去重，分块带偏移/长度/校验和，重组校验连续性与总大小。
 * 压缩字节不要求与 Go 逐字节一致（批量对象名由分片集合决定），但清单 JSON 字段与顺序对齐。
 */
object SyncBatchProtocol {

    const val MANIFEST_VERSION = 1
    const val MAX_ENTRIES = 500
    const val MAX_UNCOMPRESSED = 64 * 1024 * 1024
    const val DEFAULT_CHUNK_SIZE = 4 * 1024 * 1024
    const val MAX_CHUNK_SIZE = 16 * 1024 * 1024
    const val MAX_CHUNK_COUNT = 4096
    private const val MANIFEST_ENTRY = "manifest.json"
    private const val ENTRY_PREFIX = "shards/"

    data class Entry(val name: String, val data: ByteArray)

    data class ManifestEntry(val name: String, val size: Int, val sha256: String)

    data class Manifest(val version: Int, val createdAt: Long, val entries: List<ManifestEntry>)

    data class PackedBatch(val data: ByteArray, val manifest: Manifest)

    data class BlobRef(val sha256: String, val size: Long, val mime: String = "")

    data class BlobManifest(val version: Int, val blobs: List<BlobRef>)

    data class BlobChunk(val index: Int, val offset: Long, val length: Long, val sha256: String)

    data class ChunkData(val chunk: BlobChunk, val data: ByteArray)

    private fun validEntryName(name: String): Boolean {
        if (name.isEmpty() || name == "." || name == "..") return false
        for (ch in name) {
            val code = ch.code
            val ok = code in 48..57 || code in 65..90 || code in 97..122 || code == 45 || code == 46 || code == 95
            if (!ok) return false
        }
        return true
    }

    private fun validSha(value: String): Boolean =
        value.length == 64 && value.all { it in '0'..'9' || it in 'a'..'f' }

    private fun shaHex(data: ByteArray): String = SyncShardProtocol.digest(data)

    private fun hexOf(bytes: ByteArray): String {
        val out = StringBuilder(bytes.size * 2)
        for (b in bytes) {
            val value = b.toInt() and 0xff
            out.append("0123456789abcdef"[value ushr 4])
            out.append("0123456789abcdef"[value and 0x0f])
        }
        return out.toString()
    }

    /** 远端同步协议 v2 标记对象（与 Go SyncProtocolV2Marker 同名同内容）。 */
    const val PROTOCOL_V2_MARKER = "protocol-v2.json"
    const val PROTOCOL_V2_CONTENT = "{\"version\":2}"

    /** 批量对象名：batch-<sha256(排序后的 name:digest\n 列表)>.zip，与 Go batchObjectName 一致。 */
    fun batchObjectName(entries: List<Entry>): String {
        if (entries.isEmpty()) throw IllegalArgumentException("批量分片不能为空")
        val sorted = entries.sortedBy { it.name }
        val hash = java.security.MessageDigest.getInstance("SHA-256")
        for (entry in sorted) {
            hash.update((entry.name + ":" + shaHex(entry.data) + "\n").toByteArray(Charsets.UTF_8))
        }
        return "batch-" + hexOf(hash.digest()) + ".zip"
    }

    /** 判断远端对象名是否是批量包（batch-<64位十六进制>.zip）。 */
    fun isBatchName(name: String): Boolean {
        if (!name.startsWith("batch-") || !name.endsWith(".zip")) return false
        val digest = name.removePrefix("batch-").removeSuffix(".zip")
        return digest.length == 64 && validSha(digest)
    }

    fun manifestJson(manifest: Manifest): String {
        val out = StringBuilder()
        out.append("{\"version\":").append(manifest.version)
        out.append(",\"createdAt\":").append(manifest.createdAt)
        out.append(",\"entries\":[")
        manifest.entries.forEachIndexed { index, entry ->
            if (index > 0) out.append(',')
            out.append("{\"name\":").append(SyncShardProtocol.goJsonString(entry.name))
            out.append(",\"size\":").append(entry.size)
            out.append(",\"sha256\":").append(SyncShardProtocol.goJsonString(entry.sha256))
            out.append('}')
        }
        out.append("]}")
        return out.toString()
    }

    fun parseManifest(raw: String): Manifest {
        val root = Json.parseToJsonElement(raw).jsonObject
        val version = root["version"]?.jsonPrimitive?.content?.toIntOrNull()
            ?: throw IllegalArgumentException("批量分片清单缺少版本")
        val createdAt = root["createdAt"]?.jsonPrimitive?.content?.toLongOrNull() ?: 0L
        val entries = (root["entries"] as? JsonArray ?: throw IllegalArgumentException("批量分片清单缺少条目"))
            .map { element ->
                val obj = element.jsonObject
                ManifestEntry(
                    name = obj["name"]?.jsonPrimitive?.content ?: throw IllegalArgumentException("清单条目缺少名称"),
                    size = obj["size"]?.jsonPrimitive?.content?.toIntOrNull() ?: throw IllegalArgumentException("清单条目缺少大小"),
                    sha256 = obj["sha256"]?.jsonPrimitive?.content ?: throw IllegalArgumentException("清单条目缺少校验值"),
                )
            }
        return Manifest(version, createdAt, entries)
    }

    fun pack(entries: List<Entry>, now: Long): PackedBatch {
        if (entries.isEmpty()) throw IllegalArgumentException("批量分片不能为空")
        if (entries.size > MAX_ENTRIES) throw IllegalArgumentException("批量分片超过上限 $MAX_ENTRIES 条")
        val byName = LinkedHashMap<String, ByteArray>()
        var total = 0
        for (entry in entries) {
            if (!validEntryName(entry.name)) throw IllegalArgumentException("分片名无效：${entry.name}")
            if (byName.containsKey(entry.name)) throw IllegalArgumentException("批量分片包含重复名字：${entry.name}")
            total += entry.data.size
            if (total > MAX_UNCOMPRESSED) throw IllegalArgumentException("批量分片总大小超过 64 MB 上限")
            byName[entry.name] = entry.data
        }
        val names = byName.keys.sorted()
        val manifest = Manifest(
            version = MANIFEST_VERSION,
            createdAt = now,
            entries = names.map { ManifestEntry(it, byName[it]!!.size, shaHex(byName[it]!!)) },
        )
        val buffer = ByteArrayOutputStream()
        ZipOutputStream(buffer).use { zip ->
            val manifestBytes = manifestJson(manifest).toByteArray(Charsets.UTF_8)
            zip.putNextEntry(zipEntry(MANIFEST_ENTRY, now, manifestBytes.size))
            zip.write(manifestBytes)
            zip.closeEntry()
            for (name in names) {
                val data = byName[name]!!
                zip.putNextEntry(zipEntry(ENTRY_PREFIX + name, now, data.size))
                zip.write(data)
                zip.closeEntry()
            }
        }
        return PackedBatch(buffer.toByteArray(), manifest)
    }

    private fun zipEntry(name: String, now: Long, size: Int): ZipEntry {
        val entry = ZipEntry(name)
        if (now > 0) entry.time = now
        entry.size = size.toLong()
        return entry
    }

    fun unpack(data: ByteArray): List<Entry> {
        try {
            return unpackInternal(data)
        } catch (e: IllegalArgumentException) {
            throw e
        } catch (e: Exception) {
            throw IllegalArgumentException("批量分片损坏或格式无效", e)
        }
    }

    private fun unpackInternal(data: ByteArray): List<Entry> {
        if (data.isEmpty()) throw IllegalArgumentException("批量分片为空")
        val files = LinkedHashMap<String, ByteArray>()
        var manifest: Manifest? = null
        var total = 0
        var count = 0
        ZipInputStream(ByteArrayInputStream(data)).use { zip ->
            while (true) {
                val entry = zip.nextEntry ?: break
                count++
                if (count > MAX_ENTRIES + 1) throw IllegalArgumentException("批量分片条目数超过上限")
                val content = readLimited(zip, MAX_UNCOMPRESSED)
                total += content.size
                if (total > MAX_UNCOMPRESSED) throw IllegalArgumentException("批量分片总大小超过上限")
                when {
                    entry.name == MANIFEST_ENTRY -> manifest = parseManifest(String(content, Charsets.UTF_8))
                    entry.name.startsWith(ENTRY_PREFIX) -> {
                        val name = entry.name.removePrefix(ENTRY_PREFIX)
                        if (!validEntryName(name)) throw IllegalArgumentException("批量分片包含无效条目名")
                        if (files.containsKey(name)) throw IllegalArgumentException("批量分片包含重复条目")
                        files[name] = content
                    }
                    else -> throw IllegalArgumentException("批量分片包含未知条目")
                }
            }
        }
        val parsed = manifest ?: throw IllegalArgumentException("批量分片缺少 manifest.json")
        if (parsed.version != MANIFEST_VERSION) throw IllegalArgumentException("批量分片清单版本不受支持")
        if (parsed.entries.isEmpty() || parsed.entries.size != files.size) {
            throw IllegalArgumentException("批量分片清单与内容数量不一致")
        }
        val seen = mutableSetOf<String>()
        val out = ArrayList<Entry>(parsed.entries.size)
        for (item in parsed.entries) {
            if (item.name.isEmpty() || !seen.add(item.name)) throw IllegalArgumentException("批量分片清单条目无效或重复")
            val content = files[item.name] ?: throw IllegalArgumentException("批量分片缺少清单中的条目：${item.name}")
            if (content.size != item.size || shaHex(content) != item.sha256) {
                throw IllegalArgumentException("批量分片条目校验失败：${item.name}")
            }
            out.add(Entry(item.name, content))
        }
        out.sortBy { it.name }
        return out
    }

    private fun readLimited(input: java.io.InputStream, limit: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        var total = 0
        while (true) {
            val read = input.read(buffer)
            if (read < 0) break
            total += read
            if (total > limit) throw IllegalArgumentException("批量分片条目过大")
            out.write(buffer, 0, read)
        }
        return out.toByteArray()
    }

    fun buildBlobManifest(refs: List<BlobRef>): BlobManifest {
        if (refs.isEmpty()) throw IllegalArgumentException("媒体 blob 清单不能为空")
        val bySha = HashMap<String, BlobRef>()
        for (ref in refs) {
            val sha = ref.sha256.trim().lowercase()
            if (!validSha(sha)) throw IllegalArgumentException("媒体 blob 校验标识无效")
            if (ref.size < 0) throw IllegalArgumentException("媒体 blob 大小不能为负")
            val existing = bySha[sha]
            if (existing != null) {
                if (existing.size != ref.size) throw IllegalArgumentException("同一媒体 blob 的大小不一致")
                continue
            }
            bySha[sha] = BlobRef(sha, ref.size, ref.mime.trim())
        }
        val sorted = bySha.keys.sorted().map { bySha[it]!! }
        return BlobManifest(MANIFEST_VERSION, sorted)
    }

    fun blobManifestJson(manifest: BlobManifest): String {
        val out = StringBuilder()
        out.append("{\"version\":").append(manifest.version).append(",\"blobs\":[")
        manifest.blobs.forEachIndexed { index, blob ->
            if (index > 0) out.append(',')
            out.append("{\"sha256\":").append(SyncShardProtocol.goJsonString(blob.sha256))
            out.append(",\"size\":").append(blob.size)
            if (blob.mime.isNotEmpty()) out.append(",\"mime\":").append(SyncShardProtocol.goJsonString(blob.mime))
            out.append('}')
        }
        out.append("]}")
        return out.toString()
    }

    fun parseBlobManifest(raw: String): BlobManifest {
        val root = Json.parseToJsonElement(raw).jsonObject
        val version = root["version"]?.jsonPrimitive?.content?.toIntOrNull()
            ?: throw IllegalArgumentException("媒体 blob 清单缺少版本")
        val blobs = (root["blobs"] as? JsonArray ?: throw IllegalArgumentException("媒体 blob 清单缺少条目"))
            .map { element ->
                val obj: JsonObject = element.jsonObject
                BlobRef(
                    sha256 = obj["sha256"]?.jsonPrimitive?.content ?: throw IllegalArgumentException("blob 缺少校验标识"),
                    size = obj["size"]?.jsonPrimitive?.content?.toLongOrNull() ?: throw IllegalArgumentException("blob 缺少大小"),
                    mime = obj["mime"]?.jsonPrimitive?.content ?: "",
                )
            }
        return BlobManifest(version, blobs)
    }

    fun missingBlobs(manifest: BlobManifest, hasRemote: (String) -> Boolean): List<BlobRef> =
        manifest.blobs.filter { !hasRemote(it.sha256) }

    fun splitBlob(data: ByteArray, chunkSize: Int = DEFAULT_CHUNK_SIZE): List<BlobChunk> {
        if (data.isEmpty()) throw IllegalArgumentException("媒体内容不能为空")
        if (chunkSize == 0) return splitBlob(data, DEFAULT_CHUNK_SIZE)
        if (chunkSize < 0) throw IllegalArgumentException("分块大小不能为负")
        if (chunkSize > MAX_CHUNK_SIZE) throw IllegalArgumentException("分块大小不能超过 ${MAX_CHUNK_SIZE / 1024 / 1024} MB")
        val count = (data.size + chunkSize - 1) / chunkSize
        if (count > MAX_CHUNK_COUNT) throw IllegalArgumentException("媒体分块数量超过上限 $MAX_CHUNK_COUNT")
        val chunks = ArrayList<BlobChunk>(count)
        var offset = 0
        while (offset < data.size) {
            val end = minOf(offset + chunkSize, data.size)
            chunks.add(BlobChunk(chunks.size, offset.toLong(), (end - offset).toLong(), shaHex(data.copyOfRange(offset, end))))
            offset = end
        }
        return chunks
    }

    fun reassembleBlob(totalSize: Long, parts: List<ChunkData>): ByteArray {
        if (totalSize <= 0) throw IllegalArgumentException("媒体总大小无效")
        if (parts.isEmpty()) throw IllegalArgumentException("媒体分块不能为空")
        if (parts.size > MAX_CHUNK_COUNT) throw IllegalArgumentException("媒体分块数量超过上限 $MAX_CHUNK_COUNT")
        val sorted = parts.sortedBy { it.chunk.index }
        val out = ByteArrayOutputStream()
        var expectedOffset = 0L
        for ((i, part) in sorted.withIndex()) {
            if (part.chunk.index != i) throw IllegalArgumentException("媒体分块索引不连续")
            if (part.chunk.offset != expectedOffset) throw IllegalArgumentException("媒体分块偏移不连续")
            if (part.data.size.toLong() != part.chunk.length) throw IllegalArgumentException("媒体分块长度不一致")
            if (part.chunk.length <= 0 || part.chunk.length > MAX_CHUNK_SIZE) throw IllegalArgumentException("媒体分块大小无效")
            if (shaHex(part.data) != part.chunk.sha256) throw IllegalArgumentException("媒体分块校验失败")
            expectedOffset += part.chunk.length
            out.write(part.data)
        }
        if (expectedOffset != totalSize || out.size().toLong() != totalSize) {
            throw IllegalArgumentException("媒体分块总大小与清单不一致")
        }
        return out.toByteArray()
    }
}
