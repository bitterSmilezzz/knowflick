package com.knowflick.app.ai

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer

/** 录音转写端点（`/audio/transcriptions`）全链路：multipart、鉴权、响应解析与错误口径。 */
class AiServiceTranscribeTest {

    @Test
    fun postsMultipartToTranscriptionEndpointAndParsesText() = runTest {
        val server = MockWebServer()
        server.enqueue(MockResponse().setBody("{\"text\":\"  会议转写结果  \"}"))
        server.start()
        try {
            val service = AiService(client = okhttp3.OkHttpClient(), retryBaseDelayMs = 1)
            val settings = AiSettings(baseURL = server.url("/v1").toString(), model = "test-model")
            val audio = "fake-m4a-bytes".toByteArray()
            val text = service.transcribeAudio(settings, apiKey = "k", fileName = "rec-1.m4a", audio = audio)
            assertEquals("会议转写结果", text)
            val recorded = server.takeRequest()
            assertEquals("/v1/audio/transcriptions", recorded.path)
            // 回环地址属于免密本地部署：与既有 ping/completion 口径一致，不发 Authorization。
            assertNull(recorded.getHeader("Authorization"))
            val body = recorded.body.readUtf8()
            assertTrue(body.contains("name=\"file\"; filename=\"rec-1.m4a\""), body.take(300))
            assertTrue(body.contains("name=\"model\""))
            assertTrue(body.contains(AiService.DEFAULT_TRANSCRIPTION_MODEL))
            assertTrue(body.contains("fake-m4a-bytes"))
        } finally {
            server.shutdown()
        }
    }

    @Test
    fun errorsAreExplicitForMissingTextEmptyAudioAndStatus() = runTest {
        val server = MockWebServer()
        server.start()
        val service = AiService(client = okhttp3.OkHttpClient(), retryBaseDelayMs = 1)
        val settings = AiSettings(baseURL = server.url("/v1").toString(), model = "m")
        assertFailsWith<AiError.BadRequest> {
            service.transcribeAudio(settings, apiKey = "k", fileName = "a.m4a", audio = ByteArray(0))
        }
        assertFailsWith<AiError.MissingKey> {
            service.transcribeAudio(
                AiSettings(baseURL = "https://example.com/v1", model = "m"),
                apiKey = "",
                fileName = "a.m4a",
                audio = "x".toByteArray(),
            )
        }
        server.enqueue(MockResponse().setBody("{\"ok\":true}"))
        val missing = assertFailsWith<AiError.Parse> {
            service.transcribeAudio(settings, apiKey = "k", fileName = "a.m4a", audio = "x".toByteArray())
        }
        assertTrue(missing.message.orEmpty().contains("缺少 text"))
        server.enqueue(MockResponse().setResponseCode(401).setBody("{\"error\":{\"message\":\"bad key\"}}"))
        val http = assertFailsWith<AiError.HttpStatus> {
            service.transcribeAudio(settings, apiKey = "bad", fileName = "a.m4a", audio = "x".toByteArray())
        }
        assertEquals(401, http.code)
        server.shutdown()
    }

    @Test
    fun transcriptionUrlHandlesBareHostAndChatSuffix() {
        assertEquals(
            "https://api.example.com/v1/audio/transcriptions",
            AiService.transcriptionURL("https://api.example.com").toString(),
        )
        assertEquals(
            "https://api.example.com/v1/audio/transcriptions",
            AiService.transcriptionURL("https://api.example.com/v1/chat/completions").toString(),
        )
        assertEquals(
            "https://proxy.example.com/openai/audio/transcriptions",
            AiService.transcriptionURL("https://proxy.example.com/openai/").toString(),
        )
    }
}
