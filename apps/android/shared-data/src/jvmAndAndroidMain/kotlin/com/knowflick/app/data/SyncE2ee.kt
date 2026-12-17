package com.knowflick.app.data

import java.io.ByteArrayOutputStream
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec
import org.bouncycastle.crypto.generators.Argon2BytesGenerator
import org.bouncycastle.crypto.params.Argon2Parameters

/**
 * 同步 E2EE 容器（与 Go `internal/e2ee` 逐字节对齐，D-01 / WP-09 跨端加密对等）。
 *
 * 容器格式（自描述头）：
 *  - `[0..5]` 魔数 `KFENC\0`，`[6]` 版本（1 = 历史 SHA-256 迭代链，2 = Argon2id），`[7]` 保留；
 *  - v2：LE u32 t / memory(KiB) / threads，再 salt(16) + nonce(12) + AES-256-GCM 密文（含 16 字节 tag）；
 *  - v1 只有 LE u32 iterations，其余布局相同。
 * 密钥派生参数与 Go 默认一致：Argon2id(t=3, memory=64 MiB, threads=4, keyLen=32, version=0x13)。
 * 密文被篡改或口令不对时 GCM 认证失败，绝不返回坏数据。
 */
object SyncE2ee {

    const val VERSION_LEGACY = 1
    const val VERSION_ARGON2ID = 2
    const val DEFAULT_LEGACY_ITERATIONS = 210_000
    const val ARGON_TIME = 3
    const val ARGON_MEMORY_KIB = 64 * 1024
    const val ARGON_THREADS = 4
    const val KEY_SIZE = 32
    const val SALT_SIZE = 16
    const val NONCE_SIZE = 12
    private const val HEADER_SIZE = 8
    private const val ARGON_PARAM_BYTES = 12
    private const val MIN_SIZE = HEADER_SIZE + 4 + SALT_SIZE + NONCE_SIZE

    private val MAGIC = byteArrayOf(
        'K'.code.toByte(), 'F'.code.toByte(), 'E'.code.toByte(),
        'N'.code.toByte(), 'C'.code.toByte(), 0,
    )
    private val random = SecureRandom()

    private fun header(version: Int): ByteArray = byteArrayOf(
        MAGIC[0], MAGIC[1], MAGIC[2], MAGIC[3], MAGIC[4], MAGIC[5],
        version.toByte(), 0,
    )

    private fun randomBytes(size: Int): ByteArray = ByteArray(size).also { random.nextBytes(it) }

    private fun checkPassphrase(passphrase: String) {
        if (passphrase.isEmpty()) {
            throw IllegalArgumentException("口令不能为空——空口令的加密等于没加密")
        }
    }

    /** 与 Go `e2ee.IsEnvelope` 一致：只比前 6 字节魔数（版本位可变化）。 */
    fun isEnvelope(blob: ByteArray): Boolean {
        if (blob.size < HEADER_SIZE) return false
        for (i in 0 until 6) {
            if (blob[i] != MAGIC[i]) return false
        }
        return true
    }

    private fun writeLe32(out: ByteArrayOutputStream, value: Int) {
        out.write(value and 0xff)
        out.write((value ushr 8) and 0xff)
        out.write((value ushr 16) and 0xff)
        out.write((value ushr 24) and 0xff)
    }

    private fun readLe32(blob: ByteArray, offset: Int): Int =
        (blob[offset].toInt() and 0xff) or
            ((blob[offset + 1].toInt() and 0xff) shl 8) or
            ((blob[offset + 2].toInt() and 0xff) shl 16) or
            ((blob[offset + 3].toInt() and 0xff) shl 24)

    private fun buildEnvelope(
        version: Int,
        paramsPrefix: ByteArray,
        salt: ByteArray,
        nonce: ByteArray,
        ciphertext: ByteArray,
    ): ByteArray {
        val out = ByteArrayOutputStream(HEADER_SIZE + paramsPrefix.size + SALT_SIZE + NONCE_SIZE + ciphertext.size)
        out.write(header(version))
        out.write(paramsPrefix)
        out.write(salt)
        out.write(nonce)
        out.write(ciphertext)
        return out.toByteArray()
    }

    private fun deriveArgon2(
        passphrase: String,
        salt: ByteArray,
        t: Int,
        memoryKiB: Int,
        threads: Int,
    ): ByteArray {
        val params = Argon2Parameters.Builder(Argon2Parameters.ARGON2_id)
            .withVersion(Argon2Parameters.ARGON2_VERSION_13)
            .withIterations(t)
            .withMemoryAsKB(memoryKiB)
            .withParallelism(threads)
            .withSalt(salt)
            .build()
        val generator = Argon2BytesGenerator()
        generator.init(params)
        val key = ByteArray(KEY_SIZE)
        generator.generateBytes(passphrase.toByteArray(Charsets.UTF_8), key, 0, key.size)
        return key
    }

    private fun deriveLegacy(passphrase: String, salt: ByteArray, iterations: Int): ByteArray {
        var key = MessageDigest.getInstance("SHA-256").digest(salt)
        val passBytes = passphrase.toByteArray(Charsets.UTF_8)
        val counter = ByteArray(4)
        val digest = MessageDigest.getInstance("SHA-256")
        for (i in 0 until iterations) {
            counter[0] = (i and 0xff).toByte()
            counter[1] = ((i ushr 8) and 0xff).toByte()
            counter[2] = ((i ushr 16) and 0xff).toByte()
            counter[3] = ((i ushr 24) and 0xff).toByte()
            digest.reset()
            digest.update(key)
            digest.update(passBytes)
            digest.update(counter)
            key = digest.digest()
        }
        return key
    }

    private fun gcmEncrypt(key: ByteArray, nonce: ByteArray, plaintext: ByteArray): ByteArray {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
        return cipher.doFinal(plaintext)
    }

    private fun gcmDecrypt(key: ByteArray, nonce: ByteArray, ciphertext: ByteArray): ByteArray {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
        return cipher.doFinal(ciphertext)
    }

    private data class Envelope(
        val version: Int,
        val legacyIterations: Int,
        val t: Int,
        val memory: Int,
        val threads: Int,
        val salt: ByteArray,
        val nonce: ByteArray,
        val ciphertext: ByteArray,
    )

    private fun parseEnvelope(blob: ByteArray): Envelope {
        if (blob.size < MIN_SIZE) {
            throw IllegalArgumentException("这不是 KnowFlick 加密备份（头都不完整）")
        }
        for (i in 0 until 6) {
            if (blob[i] != MAGIC[i]) throw IllegalArgumentException("这不是 KnowFlick 加密备份")
        }
        val version = blob[6].toInt() and 0xff
        var offset = HEADER_SIZE
        var legacyIterations = 0
        var t = 0
        var memory = 0
        var threads = 0
        when (version) {
            VERSION_LEGACY -> {
                legacyIterations = readLe32(blob, offset)
                offset += 4
            }
            VERSION_ARGON2ID -> {
                t = readLe32(blob, offset)
                memory = readLe32(blob, offset + 4)
                threads = readLe32(blob, offset + 8)
                offset += ARGON_PARAM_BYTES
                // 坏头不能让 Argon2 拿离谱的内存量把进程拖死。
                if (t == 0 || memory < 8 || memory > 4 * 1024 * 1024 || threads == 0) {
                    throw IllegalArgumentException("加密参数不合理（t=$t, m=$memory, p=$threads）——文件可能已损坏")
                }
            }
            else -> throw IllegalArgumentException(
                "加密版本 $version 不认识——本版本只认 1 与 2；请用更新版本的应用打开",
            )
        }
        val salt = blob.copyOfRange(offset, offset + SALT_SIZE)
        offset += SALT_SIZE
        val nonce = blob.copyOfRange(offset, offset + NONCE_SIZE)
        offset += NONCE_SIZE
        val ciphertext = blob.copyOfRange(offset, blob.size)
        return Envelope(version, legacyIterations, t, memory, threads, salt, nonce, ciphertext)
    }

    private const val BAD_PASSPHRASE = "口令不对，或文件在服务端被改动（认证校验没过）。忘记口令无法找回——这是端到端加密的代价"

    /** 单次加密（与 Go `e2ee.Encrypt` 对齐，始终写 v2 Argon2id）。 */
    fun encrypt(passphrase: String, plaintext: ByteArray): ByteArray {
        checkPassphrase(passphrase)
        val salt = randomBytes(SALT_SIZE)
        val nonce = randomBytes(NONCE_SIZE)
        val key = deriveArgon2(passphrase, salt, ARGON_TIME, ARGON_MEMORY_KIB, ARGON_THREADS)
        val prefix = ByteArrayOutputStream().also {
            writeLe32(it, ARGON_TIME)
            writeLe32(it, ARGON_MEMORY_KIB)
            writeLe32(it, ARGON_THREADS)
        }.toByteArray()
        return buildEnvelope(
            VERSION_ARGON2ID, prefix, salt, nonce, gcmEncrypt(key, nonce, plaintext),
        )
    }

    /** 单次解密（兼容 v1/v2；与 Go `e2ee.Decrypt` 同口径）。 */
    fun decrypt(passphrase: String, blob: ByteArray): ByteArray {
        val parsed = parseEnvelope(blob)
        val key = when (parsed.version) {
            VERSION_LEGACY -> deriveLegacy(passphrase, parsed.salt, parsed.legacyIterations)
            VERSION_ARGON2ID -> deriveArgon2(passphrase, parsed.salt, parsed.t, parsed.memory, parsed.threads)
            else -> throw IllegalArgumentException("加密版本 ${parsed.version} 不认识")
        }
        return try {
            gcmDecrypt(key, parsed.nonce, parsed.ciphertext)
        } catch (_: Exception) {
            throw IllegalArgumentException(BAD_PASSPHRASE)
        }
    }

    /**
     * 会话级加密器：**一次会话只派生一次密钥**，每片独立随机 nonce。
     * 与 Go `e2ee.NewSealer/Seal` 对齐（同一盐写进每片头部）。
     */
    class Sealer internal constructor(
        private val passphrase: String,
        private val salt: ByteArray,
        private val nonceProvider: () -> ByteArray,
    ) {
        constructor(passphrase: String) : this(passphrase, randomBytes(SALT_SIZE), { randomBytes(NONCE_SIZE) })

        private val paramsPrefix: ByteArray = ByteArrayOutputStream().also {
            writeLe32(it, ARGON_TIME)
            writeLe32(it, ARGON_MEMORY_KIB)
            writeLe32(it, ARGON_THREADS)
        }.toByteArray()

        private val key: ByteArray = run {
            checkPassphrase(passphrase)
            if (salt.size != SALT_SIZE) throw IllegalArgumentException("盐长度无效")
            deriveArgon2(passphrase, salt, ARGON_TIME, ARGON_MEMORY_KIB, ARGON_THREADS)
        }

        fun seal(plaintext: ByteArray): ByteArray {
            val nonce = nonceProvider()
            if (nonce.size != NONCE_SIZE) throw IllegalArgumentException("nonce 长度无效")
            val ciphertext = gcmEncrypt(key, nonce, plaintext)
            return buildEnvelope(VERSION_ARGON2ID, paramsPrefix, salt, nonce, ciphertext)
        }
    }

    /**
     * 会话级解密器：同一盐参数只派生一次密钥。只接受 v2 密文
     * （与 Go `Decrypter.Open` 同口径，混入 v1 明确报错而不是猜）。
     */
    class Decrypter(passphrase: String) {
        private val passphrase: String = passphrase.also { checkPassphrase(it) }
        private val keys = HashMap<String, ByteArray>()

        @Synchronized
        private fun keyFor(salt: ByteArray, t: Int, memory: Int, threads: Int): ByteArray {
            val cacheKey = salt.joinToString("") { "%02x".format(it) } + "|$t|$memory|$threads"
            keys[cacheKey]?.let { return it }
            val derived = deriveArgon2(passphrase, salt, t, memory, threads)
            keys[cacheKey] = derived
            return derived
        }

        fun open(blob: ByteArray): ByteArray {
            val parsed = parseEnvelope(blob)
            if (parsed.version != VERSION_ARGON2ID) {
                throw IllegalArgumentException(
                    "分片用的是加密版本 ${parsed.version}；通道加密只产出与解 2，请检查是否混入了旧备份格式",
                )
            }
            val key = keyFor(parsed.salt, parsed.t, parsed.memory, parsed.threads)
            return try {
                gcmDecrypt(key, parsed.nonce, parsed.ciphertext)
            } catch (_: Exception) {
                throw IllegalArgumentException(BAD_PASSPHRASE)
            }
        }
    }
}
