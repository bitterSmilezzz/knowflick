package com.knowflick.app.data

import java.util.Base64
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** 同步 E2EE 与 Go `internal/e2ee` 跨端夹具对拍 + 容器安全属性。 */
class SyncE2eeTest {

    private data class Fixture(
        val passphrase: String,
        val plaintext: ByteArray,
        val goCiphertext: ByteArray,
        val kotlinCiphertext: ByteArray,
        val legacyCiphertext: ByteArray,
    )

    private fun fixture(): Fixture {
        val raw = javaClass.getResource("/sync-e2ee-vectors.json")?.readText()
        assertTrue("黄金向量夹具缺失：sync-e2ee-vectors.json", raw != null)
        val root = Json.parseToJsonElement(raw!!).jsonObject
        fun bytes(name: String) = Base64.getDecoder().decode(root[name]!!.jsonPrimitive.content)
        return Fixture(
            passphrase = root["passphrase"]!!.jsonPrimitive.content,
            plaintext = bytes("plaintext"),
            goCiphertext = bytes("goCiphertext"),
            kotlinCiphertext = bytes("kotlinCiphertext"),
            legacyCiphertext = bytes("legacyCiphertext"),
        )
    }

    @Test
    fun decryptsGoKotlinAndLegacyVectors() {
        val f = fixture()
        assertTrue(SyncE2ee.isEnvelope(f.goCiphertext))
        assertTrue(SyncE2ee.isEnvelope(f.kotlinCiphertext))
        assertTrue(SyncE2ee.isEnvelope(f.legacyCiphertext))
        assertFalse(SyncE2ee.isEnvelope("plain json".toByteArray()))

        assertArrayEquals(f.plaintext, SyncE2ee.decrypt(f.passphrase, f.goCiphertext))
        assertArrayEquals(f.plaintext, SyncE2ee.decrypt(f.passphrase, f.kotlinCiphertext))
        assertArrayEquals(f.plaintext, SyncE2ee.decrypt(f.passphrase, f.legacyCiphertext))
        assertArrayEquals(f.plaintext, SyncE2ee.Decrypter(f.passphrase).open(f.goCiphertext))

        try {
            SyncE2ee.Decrypter("wrong").open(f.goCiphertext)
            fail("错误口令必须失败")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("口令不对"))
        }
        // 会话解密器只接受 v2（与 Go Decrypter.Open 同口径）。
        try {
            SyncE2ee.Decrypter(f.passphrase).open(f.legacyCiphertext)
            fail("v1 密文不应被通道解密器接受")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("加密版本 1"))
        }
    }

    @Test
    fun roundTripTamperAndEmptyPassphrase() {
        val plaintext = "同步分片明文".toByteArray()
        val blob = SyncE2ee.encrypt("口令", plaintext)
        assertArrayEquals(plaintext, SyncE2ee.decrypt("口令", blob))
        val tampered = blob.copyOf().also { it[it.size - 1] = (it[it.size - 1].toInt() xor 1).toByte() }
        try {
            SyncE2ee.decrypt("口令", tampered)
            fail("篡改密文必须失败")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("口令不对"))
        }
        try {
            SyncE2ee.encrypt("", plaintext)
            fail("空口令必须拒绝")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("口令不能为空"))
        }
        // 同内容两次加密密文不同（盐与 nonce 随机）。
        assertFalse(SyncE2ee.encrypt("口令", plaintext).contentEquals(blob))
    }

    @Test
    fun sealerSessionUsesFreshNonceAndRejectsBadParams() {
        val sealer = SyncE2ee.Sealer("会话口令")
        val first = sealer.seal("a".toByteArray())
        val second = sealer.seal("a".toByteArray())
        assertFalse("每片必须独立 nonce", first.contentEquals(second))
        val decrypter = SyncE2ee.Decrypter("会话口令")
        assertArrayEquals("a".toByteArray(), decrypter.open(first))
        assertArrayEquals("a".toByteArray(), decrypter.open(second))

        // 参数异常（t=0）必须在派生之前被拒绝，避免拖死进程。
        val bad = first.copyOf().also { it[8] = 0; it[9] = 0; it[10] = 0; it[11] = 0 }
        try {
            SyncE2ee.Decrypter("会话口令").open(bad)
            fail("坏参数必须被拒绝")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("加密参数不合理"))
        }
        // 未来版本明确报版本不认识。
        val future = first.copyOf().also { it[6] = 3 }
        try {
            SyncE2ee.decrypt("会话口令", future)
            fail("未知版本必须被拒绝")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("版本 3 不认识"))
        }
        try {
            SyncE2ee.Sealer("")
            fail("空口令 Sealer 必须拒绝")
        } catch (error: IllegalArgumentException) {
            assertTrue(error.message.orEmpty().contains("口令不能为空"))
        }
    }
}
