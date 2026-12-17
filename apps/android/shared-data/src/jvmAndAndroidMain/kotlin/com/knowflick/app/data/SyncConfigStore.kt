package com.knowflick.app.data

import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * 同步配置（P3-5.3）：WebDAV 地址与账号。
 *
 * **密码不存这里**——它进 Android Keystore（EncryptedSharedPreferences），
 * 与桌面「应用密码存独立凭据文件」同一口径。这个文件里只有地址与用户名，
 * 丢了可以重填，泄露了也不会直接给出密码。
 */
class SyncConfigStore(private val baseDir: File) : SyncConfigSink {

    init {
        baseDir.mkdirs()
    }

    /** 同步配置。地址与账号都不是秘密，但**不能为空**才有效。 */
    data class Config(
        val baseUrl: String = "",
        val username: String = "",
        /** 上次同步的设备标识；同步分片要带它，两端才能分辨「谁写的」。 */
        val deviceId: String = "",
    ) {
        /** 配好了没有——界面据此决定给不给「立即同步」按钮。 */
        val isConfigured: Boolean get() = baseUrl.isNotBlank()
    }

    private val file: File get() = File(baseDir, FILE_NAME)

    /** 读配置；文件损坏返回失败而不是空配置（空配置会让界面显示「未配置」）。 */
    override fun load(): Result<Config> {
        if (!file.exists()) return Result.success(Config())
        return try {
            val root = Json.parseToJsonElement(file.readText()) as? JsonObject
                ?: return Result.failure(IllegalStateException(CORRUPT_MESSAGE))
            Result.success(Config(
                baseUrl = root["baseUrl"]?.jsonPrimitive?.content ?: "",
                username = root["username"]?.jsonPrimitive?.content ?: "",
                deviceId = root["deviceId"]?.jsonPrimitive?.content ?: "",
            ))
        } catch (_: Exception) {
            Result.failure(IllegalStateException(CORRUPT_MESSAGE))
        }
    }

    /** 写配置。写失败要报错——「配置没存上」却显示「已保存」比不保存更糟。 */
    override fun save(config: Config): Result<Unit> {
        val payload = buildJsonObject {
            put("baseUrl", JsonPrimitive(config.baseUrl))
            put("username", JsonPrimitive(config.username))
            put("deviceId", JsonPrimitive(config.deviceId))
        }
        val temp = File(baseDir, FILE_NAME + ".tmp")
        return try {
            temp.writeText(payload.toString())
            if (AtomicFiles.replace(temp, file)) {
                Result.success(Unit)
            } else {
                Result.failure(IllegalStateException(WRITE_MESSAGE))
            }
        } catch (_: Exception) {
            temp.delete()
            Result.failure(IllegalStateException(WRITE_MESSAGE))
        }
    }

    companion object {
        const val FILE_NAME = "sync-config.json"
        const val CORRUPT_MESSAGE = "同步配置文件损坏，未做任何写入；请检查 store/sync-config.json。"
        const val WRITE_MESSAGE = "同步配置写入失败；请重试一次。"

        /** 密码在凭据存储里的账号名。与桌面 WebDAV 凭据分开，不与别的凭据混用。 */
        const val PASSWORD_ACCOUNT = "sync-webdav-password"

        /** 同步加密口令在凭据存储里的账号名（独立保存，不落配置、不进导出）。 */
        const val PASSPHRASE_ACCOUNT = "sync-e2ee-passphrase"
    }
}