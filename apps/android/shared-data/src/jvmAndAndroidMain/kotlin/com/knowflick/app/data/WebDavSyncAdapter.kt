package com.knowflick.app.data

import java.io.IOException
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.util.concurrent.TimeUnit
import okhttp3.Credentials
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import javax.xml.stream.XMLInputFactory
import javax.xml.stream.XMLStreamConstants
import javax.xml.stream.XMLStreamReader

/**
 * WebDAV 同步适配器（P3-5.3）。
 *
 * 与桌面 `internal/syncback/webdav.go` 同一套协议：
 *  - **扁平命名空间**：分片名自带 kind/id/revision，不再套子目录；
 *  - **PROPFIND Depth:1** 列举；
 *  - **Basic 鉴权**；
 *  - 上传 409/401/403 与列举 401/403/404 各自给中文原因。
 *
 * 加密不在这一层（P3-3 会在**上传之前**加密，适配器只搬字节）——
 * 这样以后换 KDF 时传输层不用重做。
 */
class WebDavSyncAdapter(
    private val baseUrl: String,
    private val username: String,
    private val password: String,
    private val client: OkHttpClient = defaultClient(),
) {

    /** 一个远端分片的引用。 */
    data class ObjectRef(val name: String, val size: Long = 0)

    /** 列举结果。WebDAV 没有服务端游标，每次都是全量。 */
    data class Page(val objects: List<ObjectRef>)

    /**
     * 分片 URL：逐段百分号编码后拼在基地址后。
     *
     * 逐段编码而不是整体编码：分片名里的 `.` 与 `-` 要保持原样，
     * 而名字里万一有斜杠要当作路径分隔（引擎不会产生，但适配器要能兜住）。
     */
    fun objectUrl(name: String): String {
        val base = baseUrl.trimEnd('/')
        val segments = name.trim('/').split('/')
            .filter { it.isNotEmpty() }
            .map { URLEncoder.encode(it, StandardCharsets.UTF_8.name()).replace("+", "%20") }
        return base + "/" + segments.joinToString("/")
    }

    /** 列举同步目录下的分片。 */
    fun list(): Result<Page> {
        val response = request("PROPFIND", objectUrl(""), null, "application/xml; charset=utf-8", "1")
            ?: return Result.failure(IOException("列举同步目录失败：网络请求没有完成"))
        return when (response.code) {
            207, 200 -> parsePropfind(response.body)
            301, 302 -> Result.failure(IOException("列举同步目录失败：服务端要求重定向，请在地址末尾补上斜杠后重试"))
            401, 403 -> Result.failure(IOException("列举同步目录失败：账号或密码不对，或该账号没有目录权限"))
            404 -> Result.failure(IOException("列举同步目录失败：目录不存在，请先在服务器上建好同步目录"))
            else -> Result.failure(IOException("列举同步目录失败：HTTP ${response.code}"))
        }
    }

    /** 下载一个分片；404 表示远端没有它（不是故障）。 */
    fun download(ref: ObjectRef): Result<ByteArray> {
        val response = request("GET", objectUrl(ref.name), null, null, null)
            ?: return Result.failure(IOException("下载同步分片失败：网络请求没有完成"))
        return when (response.code) {
            200 -> Result.success(response.body)
            404 -> Result.failure(NotFoundException())
            401, 403 -> Result.failure(IOException("下载同步分片失败：账号或密码不对，或该账号没有读取权限"))
            else -> Result.failure(IOException("下载同步分片失败：HTTP ${response.code}"))
        }
    }

    /** 写一个分片，同名覆盖（幂等）。 */
    fun upload(ref: ObjectRef, data: ByteArray): Result<Unit> {
        val response = request("PUT", objectUrl(ref.name), data, "application/octet-stream", null)
            ?: return Result.failure(IOException("上传同步分片失败：网络请求没有完成"))
        return when (response.code) {
            200, 201, 204 -> Result.success(Unit)
            409 -> Result.failure(IOException("上传同步分片失败：目标目录不存在，请在服务器上建好同步目录后重试"))
            401, 403 -> Result.failure(IOException("上传同步分片失败：账号或密码不对，或该账号没有写入权限"))
            412 -> Result.failure(IOException("上传同步分片失败：服务端要求条件请求（If-Match），该服务端不支持本应用的同步方式"))
            else -> Result.failure(IOException("上传同步分片失败：HTTP ${response.code}"))
        }
    }

    /** 删一个分片；404 与 410 都算成功（同步重放要幂等）。 */
    fun delete(ref: ObjectRef): Result<Unit> {
        val response = request("DELETE", objectUrl(ref.name), null, null, null)
            ?: return Result.failure(IOException("删除同步分片失败：网络请求没有完成"))
        return when (response.code) {
            200, 204, 404, 410 -> Result.success(Unit)
            401, 403 -> Result.failure(IOException("删除同步分片失败：账号或密码不对，或该账号没有删除权限"))
            else -> Result.failure(IOException("删除同步分片失败：HTTP ${response.code}"))
        }
    }

    private data class RawResponse(val code: Int, val body: ByteArray)

    private fun request(
        method: String,
        url: String,
        body: ByteArray?,
        contentType: String?,
        depth: String?,
    ): RawResponse? {
        val builder = Request.Builder().url(url)
        if (username.isNotEmpty()) {
            builder.header("Authorization", Credentials.basic(username, password))
        }
        if (contentType != null) {
            builder.header("Content-Type", contentType)
        }
        if (depth != null) {
            builder.header("Depth", depth)
        }
        val payload = when {
            body != null -> body.toRequestBody(contentType?.toMediaType())
            method == "PROPFIND" -> propfindBody.toRequestBody("application/xml; charset=utf-8".toMediaType())
            // GET / DELETE **不能**带请求体：okhttp 直接拒绝（实测报
            // "method GET must not have a request body"）。
            // 桌面那边用 strings.Reader 传空串，行为一样——这里是真实客户端才暴露的问题。
            method == "GET" || method == "DELETE" -> null
            else -> ByteArray(0).toRequestBody(null)
        }
        if (payload == null) {
            builder.method(method, null)
        } else {
            builder.method(method, payload)
        }
        return try {
            client.newCall(builder.build()).execute().use { response ->
                RawResponse(response.code, response.body?.bytes() ?: ByteArray(0))
            }
        } catch (e: IOException) {
            null
        }
    }

    /**
     * PROPFIND 的请求体。
     *
     * 曾经写成 `<getcontentlength</getcontentlength>`（少一个尖括号），是无效 XML——
     * 假服务端不校验请求体所以没暴露，真实 WebDAV 直接回 400。
     * 教训：凡是「我们自己生成的协议报文」，假对端不校验就等于没测。
     */
    private val propfindBody = """
        <?xml version="1.0" encoding="utf-8"?>
        <propfind xmlns="DAV:"><prop><getcontentlength/><getetag/><resourcetype/></prop></propfind>
    """.trimIndent().toByteArray(StandardCharsets.UTF_8)

    /**
     * 解析 PROPFIND 的多状态响应。
     *
     * 两条容易错的地方（与桌面 parsePropfind 同一口径）：
     *  1. 响应里**包含目录自身**（href 结尾带斜杠），必须排除，否则第一次同步
     *     就把「目录」当成一个分片去下载；
     *  2. href 是 URL 里的一段，可能被百分号转义、也可能带服务端前缀，
     *     所以按「最后一个路径段」反向解码得出分片名——不能用整体前缀裁剪，
     *     因为服务端返回的前缀常常与请求路径不一致（实测 Nextcloud 会加 /remote.php/…）。
     */
    fun parsePropfind(payload: ByteArray): Result<Page> {
        return try {
            val refs = mutableListOf<ObjectRef>()
            val seen = mutableSetOf<String>()
            // 用 JDK 自带的 StAX 而不是 XmlPullParser：后者是 Android 专属类，
            // :shared-data 的 JVM 测试就跑不了——而这层解析正是最需要跨端对拍的。
            val factory = XMLInputFactory.newInstance()
            factory.setProperty(XMLInputFactory.IS_SUPPORTING_EXTERNAL_ENTITIES, false)
            factory.setProperty(XMLInputFactory.SUPPORT_DTD, false)
            val reader: XMLStreamReader = factory.createXMLStreamReader(payload.inputStream(), "UTF-8")
            var href: String? = null
            var inResponse = false
            while (reader.hasNext()) {
                when (reader.next()) {
                    XMLStreamConstants.START_ELEMENT -> {
                        val tag = localName(reader)
                        if (tag.equals("response", ignoreCase = true)) {
                            inResponse = true
                            href = null
                        } else if (inResponse && tag.equals("href", ignoreCase = true)) {
                            href = reader.elementText.trim()
                        }
                    }
                    XMLStreamConstants.END_ELEMENT -> {
                        val tag = localName(reader)
                        if (tag.equals("response", ignoreCase = true)) {
                            inResponse = false
                            if (!href.isNullOrBlank() && !href.endsWith("/")) {
                                val name = decodeLastSegment(href)
                                if (name.isNotEmpty() && seen.add(name)) {
                                    refs.add(ObjectRef(name))
                                }
                            }
                            href = null
                        }
                    }
                }
            }
            reader.close()
            Result.success(Page(refs.sortedBy { it.name }))
        } catch (e: Exception) {
            Result.failure(IOException("列举同步目录失败：服务端返回的不是有效 XML", e))
        }
    }

    /**
     * 取元素本地名（去掉命名空间前缀）。
     *
     * 服务端通常写 `D:href`（前缀是 DAV: 的别名），带前缀的名字与不带的不一样，
     * 直接比较字符串会漏掉所有 href。
     */
    private fun localName(reader: XMLStreamReader): String {
        val local = reader.localName
        if (local != null) return local
        val name = reader.name ?: return ""
        val prefix = name.prefix ?: return name.localPart
        return name.localPart
    }

    /** 取 href 的最后一个路径段并解码。 */
    private fun decodeLastSegment(href: String): String {
        val trimmed = href.trimEnd('/')
        val segment = trimmed.substringAfterLast('/')
        return try {
            URLDecoder.decode(segment, StandardCharsets.UTF_8.name())
        } catch (_: Exception) {
            segment
        }
    }

    companion object {
        /** 远端没有这个对象。用单独的类型，调用方才能把它与「故障」区分开。 */
        class NotFoundException : IOException("远端没有这个对象")

        fun defaultClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(120, TimeUnit.SECONDS)
            .writeTimeout(120, TimeUnit.SECONDS)
            .followRedirects(false)
            .build()
    }
}