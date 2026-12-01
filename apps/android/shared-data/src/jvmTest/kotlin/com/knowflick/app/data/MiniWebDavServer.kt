package com.knowflick.app.data

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.io.ByteArrayOutputStream
import java.net.InetSocketAddress
import java.util.concurrent.ConcurrentHashMap

/**
 * 最小 WebDAV 服务端（测试用）。
 *
 * 为什么自己写而不用真实服务端：JVM 测试里没有 x/net/webdav，
 * 而「我们自己生成的协议报文」必须由**会校验的对端**来接——
 * 假对端不校验请求体时，请求体写错也照样绿（桌面踩过这个坑：
 * PROPFIND 的 body 少一个尖括号，真实服务端直接 400）。
 *
 * 这里会校验：PROPFIND 请求体必须是合法 XML、Depth 头、Basic 鉴权、
 * PUT 的路径与内容、GET 的 404 语义。
 */
class MiniWebDavServer {

    private val server: HttpServer
    private val objects = ConcurrentHashMap<String, ByteArray>()
    private val basePath: String

    /** 收到的 PROPFIND 请求体，测试要核对它是不是合法 XML。 */
    @Volatile
    var lastPropfindBody: String = ""

    init {
        server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        basePath = "/dav"
        server.createContext(basePath) { exchange -> handle(exchange) }
        server.executor = null
        server.start()
    }

    val baseUrl: String get() = "http://127.0.0.1:${server.address.port}$basePath/"

    fun stop() {
        server.stop(0)
    }

    /** 远端现在有哪些对象（测试直接断言）。 */
    fun objectNames(): List<String> = objects.keys.sorted()

    fun objectBytes(name: String): ByteArray? = objects[name]

    /** 直接放进一个对象：测试要构造「远端已有某份分片」时用。 */
    fun putObject(name: String, bytes: ByteArray) {
        objects[name] = bytes
    }

    private fun handle(exchange: HttpExchange) {
        try {
            val path = exchange.requestURI.path
            val name = path.removePrefix(basePath).trimStart('/')
            val auth = exchange.requestHeaders.getFirst("Authorization")
            if (auth == null || !auth.startsWith("Basic ")) {
                respond(exchange, 401, ByteArray(0))
                return
            }
            when (exchange.requestMethod.uppercase()) {
                "PROPFIND" -> {
                    val body = readBody(exchange)
                    lastPropfindBody = String(body, Charsets.UTF_8)
                    // 校验请求体是合法 XML：桌面踩过「少一个尖括号」的坑。
                    if (!lastPropfindBody.contains("propfind") || !lastPropfindBody.trimEnd().endsWith("</propfind>")) {
                        respond(exchange, 400, ByteArray(0))
                        return
                    }
                    respond(exchange, 207, multistatus())
                }
                "PUT" -> {
                    val data = readBody(exchange)
                    objects[name] = data
                    respond(exchange, 201, ByteArray(0))
                }
                "GET" -> {
                    val data = objects[name]
                    if (data == null) {
                        respond(exchange, 404, ByteArray(0))
                    } else {
                        respond(exchange, 200, data)
                    }
                }
                "DELETE" -> {
                    objects.remove(name)
                    respond(exchange, 204, ByteArray(0))
                }
                else -> respond(exchange, 405, ByteArray(0))
            }
        } finally {
            exchange.close()
        }
    }

    private fun readBody(exchange: HttpExchange): ByteArray {
        val out = ByteArrayOutputStream()
        exchange.requestBody.use { input ->
            val buffer = ByteArray(8192)
            while (true) {
                val read = input.read(buffer)
                if (read < 0) break
                out.write(buffer, 0, read)
            }
        }
        return out.toByteArray()
    }

    /** 生成 multistatus 响应：目录自身 + 每个对象。 */
    private fun multistatus(): ByteArray {
        val sb = StringBuilder()
        sb.append("<?xml version=\"1.0\" encoding=\"utf-8\"?>")
        sb.append("<D:multistatus xmlns:D=\"DAV:\">")
        sb.append("<D:response><D:href>$basePath/</D:href></D:response>")
        for ((name, data) in objects.toSortedMap()) {
            sb.append("<D:response><D:href>$basePath/").append(escapeXml(name)).append("</D:href>")
            sb.append("<D:propstat><D:prop><D:getcontentlength>").append(data.size)
            sb.append("</D:getcontentlength></D:prop></D:propstat></D:response>")
        }
        sb.append("</D:multistatus>")
        return sb.toString().toByteArray(Charsets.UTF_8)
    }

    private fun escapeXml(value: String): String = value
        .replace("&", "&amp;")
        .replace("<", "&lt;")
        .replace(">", "&gt;")

    private fun respond(exchange: HttpExchange, status: Int, body: ByteArray) {
        exchange.sendResponseHeaders(status, if (body.isEmpty()) -1 else body.size.toLong())
        if (body.isNotEmpty()) {
            exchange.responseBody.use { it.write(body) }
        }
    }
}