package com.knowflick.app.data

import com.knowflick.app.ai.CardChatSession

/** 卡片追问会话存储接口：JSON 实现用于测试/迁移，Android 宿主可用 SQLite 实现。 */
interface ChatSessionSink {
    fun loadSession(cardId: String): CardChatSession?
    fun saveSession(session: CardChatSession): Boolean
    fun clearSession(cardId: String): Boolean
    fun getCachedSession(cardId: String): CardChatSession?
}
