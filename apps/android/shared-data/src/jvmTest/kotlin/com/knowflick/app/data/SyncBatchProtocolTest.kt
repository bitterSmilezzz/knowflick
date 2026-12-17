package com.knowflick.app.data

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class SyncBatchProtocolTest {
    private fun expectError(block: () -> Unit) {
        var failed = false
        try {
            block()
        } catch (_: IllegalArgumentException) {
            failed = true
        }
        assertTrue("应抛出 IllegalArgumentException", failed)
    }

    @Test
    fun packUnpackRoundTripAndManifestJSONMatchesGoShape() {
        val packed = SyncBatchProtocol.pack(
            listOf(
                SyncBatchProtocol.Entry("note-n2-r1.abcd", "second".toByteArray()),
                SyncBatchProtocol.Entry("note-n1-r1.efgh", "first".toByteArray()),
            ),
            5000,
        )
        assertEquals(
            "{\"version\":1,\"createdAt\":5000,\"entries\":[{\"name\":\"note-n1-r1.efgh\",\"size\":5,\"sha256\":\"${SyncShardProtocol.digest("first".toByteArray())}\"},{\"name\":\"note-n2-r1.abcd\",\"size\":6,\"sha256\":\"${SyncShardProtocol.digest("second".toByteArray())}\"}]}",
            SyncBatchProtocol.manifestJson(packed.manifest),
        )
        val entries = SyncBatchProtocol.unpack(packed.data)
        assertEquals(2, entries.size)
        assertEquals("note-n1-r1.efgh", entries[0].name)
        assertEquals("first", String(entries[0].data, Charsets.UTF_8))
        assertEquals("note-n2-r1.abcd", entries[1].name)
    }

    @Test
    fun packRejectsInvalidNamesAndDuplicates() {
        expectError { SyncBatchProtocol.pack(emptyList(), 1) }
        expectError { SyncBatchProtocol.pack(listOf(SyncBatchProtocol.Entry("", byteArrayOf(1))), 1) }
        expectError { SyncBatchProtocol.pack(listOf(SyncBatchProtocol.Entry("../evil", byteArrayOf(1))), 1) }
        expectError { SyncBatchProtocol.pack(listOf(SyncBatchProtocol.Entry("a/b", byteArrayOf(1))), 1) }
        expectError {
            SyncBatchProtocol.pack(
                listOf(SyncBatchProtocol.Entry("ok", byteArrayOf(1)), SyncBatchProtocol.Entry("ok", byteArrayOf(2))),
                1,
            )
        }
    }

    @Test
    fun unpackDetectsTamperingAndInvalidArchives() {
        expectError { SyncBatchProtocol.unpack(ByteArray(0)) }
        expectError { SyncBatchProtocol.unpack("not zip".toByteArray()) }
        val packed = SyncBatchProtocol.pack(listOf(SyncBatchProtocol.Entry("a", "hello".toByteArray())), 1)
        assertEquals(1, SyncBatchProtocol.unpack(packed.data).size)
        // 手工构造清单哈希不符的 zip：必须被检出。
        val badZip = ByteArrayOutputStream()
        ZipOutputStream(badZip).use { zip ->
            val raw = "{\"version\":1,\"createdAt\":1,\"entries\":[{\"name\":\"a\",\"size\":5,\"sha256\":\"${"0".repeat(64)}\"}]}"
            zip.putNextEntry(ZipEntry("manifest.json"))
            zip.write(raw.toByteArray())
            zip.closeEntry()
            zip.putNextEntry(ZipEntry("shards/a"))
            zip.write("hello".toByteArray())
            zip.closeEntry()
        }
        expectError { SyncBatchProtocol.unpack(badZip.toByteArray()) }
        // 未知条目与不安全路径同样拒绝。
        val unknownZip = ByteArrayOutputStream()
        ZipOutputStream(unknownZip).use { zip ->
            val raw = "{\"version\":1,\"createdAt\":1,\"entries\":[]}"
            zip.putNextEntry(ZipEntry("manifest.json"))
            zip.write(raw.toByteArray())
            zip.closeEntry()
            zip.putNextEntry(ZipEntry("other.txt"))
            zip.write("x".toByteArray())
            zip.closeEntry()
        }
        expectError { SyncBatchProtocol.unpack(unknownZip.toByteArray()) }
    }

    @Test
    fun blobManifestSortsDedupesAndFindsMissing() {
        val shaA = "a".repeat(64)
        val shaB = "B".repeat(64)
        val manifest = SyncBatchProtocol.buildBlobManifest(
            listOf(
                SyncBatchProtocol.BlobRef(shaB, 20, " audio/ogg "),
                SyncBatchProtocol.BlobRef(shaA, 10),
                SyncBatchProtocol.BlobRef(shaA, 10),
            ),
        )
        assertEquals(1, manifest.version)
        assertEquals(2, manifest.blobs.size)
        assertEquals(shaA, manifest.blobs[0].sha256)
        assertEquals(shaB.lowercase(), manifest.blobs[1].sha256)
        assertEquals("audio/ogg", manifest.blobs[1].mime)
        assertEquals(
            "{\"version\":1,\"blobs\":[{\"sha256\":\"$shaA\",\"size\":10},{\"sha256\":\"${shaB.lowercase()}\",\"size\":20,\"mime\":\"audio/ogg\"}]}",
            SyncBatchProtocol.blobManifestJson(manifest),
        )
        val parsed = SyncBatchProtocol.parseBlobManifest(SyncBatchProtocol.blobManifestJson(manifest))
        assertEquals(manifest, parsed)
        val missing = SyncBatchProtocol.missingBlobs(manifest) { it == shaA }
        assertEquals(1, missing.size)
        assertEquals(shaB.lowercase(), missing[0].sha256)
        expectError { SyncBatchProtocol.buildBlobManifest(emptyList()) }
        expectError { SyncBatchProtocol.buildBlobManifest(listOf(SyncBatchProtocol.BlobRef("short", 1))) }
        expectError { SyncBatchProtocol.buildBlobManifest(listOf(SyncBatchProtocol.BlobRef(shaA, -1))) }
        expectError {
            SyncBatchProtocol.buildBlobManifest(
                listOf(SyncBatchProtocol.BlobRef(shaA, 1), SyncBatchProtocol.BlobRef(shaA, 2)),
            )
        }
    }

    @Test
    fun splitAndReassembleBlobWithTamperDetection() {
        val data = "0123456789abcdefghij".toByteArray()
        val chunks = SyncBatchProtocol.splitBlob(data, 6)
        assertEquals(4, chunks.size)
        assertEquals(0L, chunks[0].offset)
        assertEquals(6L, chunks[1].offset)
        assertEquals(18L, chunks[3].offset)
        assertEquals(2L, chunks[3].length)
        val parts = chunks.map { chunk ->
            SyncBatchProtocol.ChunkData(chunk, data.copyOfRange(chunk.offset.toInt(), (chunk.offset + chunk.length).toInt()))
        }
        val reordered = parts.reversed()
        assertArrayEquals(data, SyncBatchProtocol.reassembleBlob(data.size.toLong(), reordered))
        val tampered = parts.toMutableList()
        val bad = parts[1].data.copyOf()
        bad[0] = 'X'.code.toByte()
        tampered[1] = SyncBatchProtocol.ChunkData(tampered[1].chunk, bad)
        expectError { SyncBatchProtocol.reassembleBlob(data.size.toLong(), tampered) }
        expectError { SyncBatchProtocol.reassembleBlob(data.size.toLong() + 1, parts) }
        expectError { SyncBatchProtocol.reassembleBlob(data.size.toLong(), parts.drop(1)) }
        expectError { SyncBatchProtocol.splitBlob(ByteArray(0), 4) }
        expectError { SyncBatchProtocol.splitBlob(data, -1) }
        expectError { SyncBatchProtocol.splitBlob(data, SyncBatchProtocol.MAX_CHUNK_SIZE + 1) }
    }
}
