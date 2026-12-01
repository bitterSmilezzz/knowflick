package com.knowflick.app.data

import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * WebDAV 适配器跨端对拍：PROPFIND 解析的期望值来自桌面 Go 引擎的实际输出。
 *
 * 解析规则最容易漂移：服务端前缀、百分号转义、目录自身、重复名字——
 * 一条对不上，安卓就会把「目录」当分片下载，或把同一份算成两个。
 */
class WebDavSyncAdapterTest {

    private fun vectors(): List<Triple<String, String, List<String>>> {
        val raw = javaClass.getResource("/sync-propfind-vectors.json")?.readText()
        assertTrue("PROPFIND 向量夹具缺失：sync-propfind-vectors.json", raw != null)
        val root = kotlinx.serialization.json.Json.parseToJsonElement(raw!!)
        val list = root as? kotlinx.serialization.json.JsonArray ?: return emptyList()
        return list.map { element ->
            val obj = element.jsonObject
            Triple(
                obj["name"]!!.jsonPrimitive.content,
                obj["xml"]!!.jsonPrimitive.content,
                (obj["expect"] as kotlinx.serialization.json.JsonArray).map { it.jsonPrimitive.content },
            )
        }
    }

    @Test
    fun androidPropfindParsingMatchesDesktop() {
        val adapter = WebDavSyncAdapter("https://example.test/dav/", "u", "p")
        for ((name, xml, expect) in vectors()) {
            val actual = adapter.parsePropfind(xml.toByteArray(Charsets.UTF_8))
            assertTrue("向量「${name}」解析应成功", actual.isSuccess)
            assertEquals(
                "向量「${name}」解析出的分片名与桌面不一致",
                expect,
                actual.getOrThrow().objects.map { it.name },
            )
        }
    }

    // 夹具本身要可信：不能是空壳。
    @Test
    fun vectorsAreNotEmpty() {
        assertTrue("PROPFIND 向量不应为空", vectors().isNotEmpty())
    }

    // 分片名里的特殊字符要逐段编码，路径分隔符不能被吞掉。
    @Test
    fun objectUrlEncodesSegments() {
        val adapter = WebDavSyncAdapter("https://example.test/dav", "u", "p")
        assertEquals("https://example.test/dav/note-a-r1.abc", adapter.objectUrl("note-a-r1.abc"))
        assertEquals("https://example.test/dav/note%20x-r1.abc", adapter.objectUrl("note x-r1.abc"))
    }

    // 解析失败的报文必须报错，不能当成「空目录」——那会让同步以为远端什么都没有。
    @Test
    fun malformedXmlReportsError() {
        val adapter = WebDavSyncAdapter("https://example.test/dav", "u", "p")
        val result = adapter.parsePropfind("not xml at all".toByteArray())
        assertTrue("坏报文必须报错", result.isFailure)
    }
}