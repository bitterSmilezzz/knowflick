package com.knowflick.app.data

import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.domain.Tombstone

/** 卡库存储后端：默认 JSON 文件用于共享测试/桌面宿主，Android 注入 SQLite 实现。 */
interface CardStorageBackend {
    fun loadCards(): List<KnowledgeCard>
    fun saveCards(cards: List<KnowledgeCard>): CardSaveResult
    fun loadSettingsJson(): String?
    fun saveSettingsJson(json: String): Boolean
    fun loadSpeechJson(): String?
    fun saveSpeechJson(json: String): Boolean
    fun loadTombstones(): List<Tombstone>
    fun saveTombstones(tombstones: List<Tombstone>): Boolean
    fun loadSearchHistory(): List<String>
    fun saveSearchHistory(history: List<String>): Boolean
}
