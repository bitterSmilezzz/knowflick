package com.knowflick.app

import com.knowflick.app.data.ChatStateHolder

import android.app.Application
import android.net.Uri
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.knowflick.app.ai.AiError
import com.knowflick.app.ai.AiService
import com.knowflick.app.ai.AiSettings
import com.knowflick.app.data.AppModel
import com.knowflick.app.data.CardStorage
import com.knowflick.app.data.CardPersistenceQueue
import com.knowflick.app.data.CardSaveResult
import com.knowflick.app.ai.CardChatMessage
import com.knowflick.app.ai.CardChatSession
import com.knowflick.app.ai.MessageSender
import com.knowflick.app.data.ChatSessionStorage
import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.data.CredentialStore
import java.io.File
import kotlinx.coroutines.launch
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.CancellationException
import com.knowflick.app.domain.search.KnowledgeSearchEngine
import com.knowflick.app.domain.search.SearchResultItem
import com.knowflick.app.domain.search.SearchSourceFilter
import com.knowflick.app.domain.NoteReachability
import com.knowflick.app.domain.SwipeDirection
import com.knowflick.app.sync.SyncClient
import com.knowflick.app.sync.SyncResult
import com.knowflick.app.sync.SyncServer
import java.security.SecureRandom

private data class SettingsSaveResult(
    val settingsSaved: Boolean,
    val credentialsSaved: Boolean,
)

/**
 * 应用级状态持有者：卡库持久化 + 卡堆状态机 + AI 服务。
 * version 自增驱动 Compose 重组；落盘经串行 IO 队列 350ms 节流合并；onPause 非阻塞 flush。
 */
class KnowFlickViewModel(application: Application) : AndroidViewModel(application) {
    val model: AppModel = AppModel(
        // 目录级共享实例：与桌面微件的写回汇入同一把 CardStorage 实例锁（A5 竞态收口）
        storage = CardStorage.shared(File(application.filesDir, "store")) {
            com.knowflick.app.data.SqliteCardBackend(application, File(application.filesDir, "store"))
        },
    )

    private val credentials: CredentialStore = com.knowflick.app.data.SystemCredentialStore(application)

    /**
     * 凭据存储是否加密（Keystore 可用）。设置页据此显示降级提示条——
     * 降级为明文是安全姿态变化，不能静默发生。
     */
    val credentialsEncrypted: Boolean
        get() = (credentials as? com.knowflick.app.data.SystemCredentialStore)?.isEncrypted ?: true
    private val aiService = AiService(
        versionName = runCatching {
            application.packageManager.getPackageInfo(application.packageName, 0).versionName
        }.getOrNull() ?: "unknown",
    )

    /** 语音播放控制器（三通道 + 磨耳朵） */
    val speech = com.knowflick.app.speech.SpeechController(application)
    var speechSettings by mutableStateOf(com.knowflick.app.speech.SpeechSettings())
        private set

    /** 重组触发器 */
    var version by mutableIntStateOf(0)
        private set

    /** 生成状态 */
    var isGenerating by mutableStateOf(false)
        private set
    var generateNotice by mutableStateOf<String?>(null)
        private set
    var persistenceNotice by mutableStateOf<String?>(null)
        private set

    /** 已保存的设置与密钥 */
    var settings: AiSettings by mutableStateOf(AiSettings())
        private set
    var isSavingSettings by mutableStateOf(false)
        private set
    var isSavingAiSettings by mutableStateOf(false)
        private set
    var isSavingSpeechSettings by mutableStateOf(false)
        private set
    var aiSaveNotice by mutableStateOf("")
        private set
    var aiSaveSucceeded by mutableStateOf(true)
        private set
    var speechSaveNotice by mutableStateOf("")
        private set
    var speechSaveSucceeded by mutableStateOf(true)
        private set
    private var apiKeySessionOverride by mutableStateOf<String?>(null)

    /**
     * 测验会话（null = 未在测验）。
     * 轮次编排（起一轮 / 下一轮 / 弱项重测 / 评分驱动 SM-2）在共享的
     * [com.knowflick.app.domain.QuizCycle] 里——桌面端接同一个测验界面，用的是同一份编排。
     * 这里只把它同步成 Compose 状态供界面读取。
     */
    var quizSession: com.knowflick.app.domain.QuizSession? by mutableStateOf(null)
        private set
    private val quizCycle = com.knowflick.app.domain.QuizCycle(model.store)

    private fun syncQuizSession() {
        quizSession = quizCycle.session
    }

    /** 卡片追问会话：状态与流式编排自 2026-09-30 起在 [ChatStateHolder]（与 macOS ChatSessionStore 同构），
     *  这里只做同名转发保持 API 不变；聊天域的新增逻辑请落在 holder，不再增长本文件。 */
    private val chat = ChatStateHolder(
        storage = com.knowflick.app.data.SqliteChatSessionStorage(application, File(application.filesDir, "store")),
        aiService = aiService,
        scope = viewModelScope,
        settingsProvider = { settings },
        apiKeyProvider = { currentApiKey() },
    )
    val chatStorage: com.knowflick.app.data.ChatSessionSink get() = chat.storage

    // 以下五个只读转发：状态转移由 ChatStateHolder 自己负责（它已搬到 :shared-data）。
    // 原先还带 setter，但全仓无人赋值——留着会迫使 :shared-data 把 setter 开成 public，
    // 等于把「谁能改会话状态」这条边界交出去。删掉比放宽可见性更对。
    val activeChatCard: KnowledgeCard? get() = chat.activeCard
    var currentChatSession: CardChatSession?
        get() = chat.currentSession
        // 转发给 holder 的 restoreSession：字段级 setter 仍不对宿主开放（见其 KDoc）
        internal set(value) { chat.restoreSession(value) }
    val isChatStreaming: Boolean get() = chat.isStreaming
    val chatErrorMessage: String? get() = chat.errorMessage
    val savedChatMessageIds: Set<String> get() = chat.savedMessageIds

    private var persistJob: Job? = null
    private val persistenceQueue = CardPersistenceQueue(model.storage, ::handlePersistenceResult)

    /** 局域网同步只在用户显式开启时监听；六位配对码防止同网段设备静默读取卡库。 */
    val syncAccessCode: String = (SecureRandom().nextInt(900_000) + 100_000).toString()
    var showSyncSheet by mutableStateOf(false)
        private set
    var isSyncServerRunning by mutableStateOf(false)
        private set
    var syncServerPort by mutableIntStateOf(8998)
        private set
    var syncLocalIp by mutableStateOf<String?>(null)
        private set
    private var syncServer: SyncServer? = null

    /** 进行中的局域网同步任务：关面板即取消（与 macOS 同步面板 PR #25 同语义） */
    private var lanSyncJob: Job? = null

    /** A5：微件落库事件收集任务；onCleared 显式取消（viewModelScope 亦会兜底） */
    private var widgetSyncJob: Job? = null

    init {
        model.bootstrap()
        // 墓碑表（SYNC_PROTOCOL.md §4）：启动时从持久化层灌入内存态，合并后写回
        model.store.loadTombstones(model.storage.loadTombstones())
        settings = loadSettings()
        com.knowflick.app.ui.common.AudioEffectHelper.isEnabled = settings.soundEffectsEnabled
        speechSettings = com.knowflick.app.speech.SpeechSettings.fromJson(model.storage.loadSpeechJson() ?: "")
            ?: com.knowflick.app.speech.SpeechSettings()
        applySpeechConfig()
        // 磨耳朵推进：系统跳过当前卡，返回下一张（与 macOS onAmbientAdvanceRequest 同语义）
        speech.onAdvanceRequest = {
            model.store.topCard?.let { current -> model.store.swipe(current, com.knowflick.app.domain.SwipeDirection.SKIP) }
            version++
            schedulePersist()
            model.store.topCard
        }
        speech.onAdvancePreviousRequest = {
            if (model.store.history.isNotEmpty()) {
                model.store.undoLastSwipe()
                version++
                schedulePersist()
                model.store.topCard
            } else {
                null
            }
        }
        speech.onSettingsChanged = { updated ->
            speechSettings = updated
            model.storage.saveSpeechJson(updated.toJson())
        }
        // A5 残留收口：微件 toggleFavorite 经 CardStorage.shared 落库后，App 内存态不知情，
        // 后续整库持久化会反向覆盖。按 id 从共享存储重读该卡并回灌内存 store——
        // 磁盘已是权威态，故只 bump version 触发重组，不再整库重写。VM 不在时无收集者，
        // 事件被丢弃，磁盘态即真相。
        widgetSyncJob = viewModelScope.launch {
            com.knowflick.app.widget.WidgetSyncBus.favoriteChanges.collect { cardId ->
                val fresh = withContext(Dispatchers.IO) {
                    model.storage.loadCards().firstOrNull { it.id == cardId }
                } ?: return@collect
                if (model.store.replaceCard(fresh)) {
                    version++
                }
            }
        }
    }

    /** 语音控制台沉浸面板显示状态 */
    var showAudioConsole by mutableStateOf(false)
        private set

    fun openAudioConsole() {
        showAudioConsole = true
    }

    fun closeAudioConsole() {
        showAudioConsole = false
    }

    private fun applySpeechConfig() {
        speech.settings = speechSettings
        speech.apiKey = credentials.read("tts.key").orEmpty()
    }

    fun saveSpeechSettings(updated: com.knowflick.app.speech.SpeechSettings, apiKey: String) {
        if (isSavingSettings) return
        isSavingSettings = true
        isSavingSpeechSettings = true
        speechSaveNotice = "正在保存语音配置…"

        viewModelScope.launch {
            val result = try {
                withContext(Dispatchers.IO) {
                    val settingsSaved = model.storage.saveSpeechJson(updated.toJson())
                    val credentialSaved = if (
                        updated.channelEnum == com.knowflick.app.speech.SpeechChannel.CLOUD && apiKey.isNotBlank()
                    ) {
                        credentials.save(apiKey, "tts.key")
                    } else {
                        credentials.delete("tts.key")
                    }
                    SettingsSaveResult(settingsSaved, credentialSaved)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                SettingsSaveResult(settingsSaved = false, credentialsSaved = false)
            }

            speechSettings = updated
            speech.settings = updated
            speech.apiKey = apiKey.takeIf {
                updated.channelEnum == com.knowflick.app.speech.SpeechChannel.CLOUD && it.isNotBlank()
            }.orEmpty()
            version++
            finishSpeechSettingsSave(result)
        }
    }

    fun currentSpeechApiKey(): String = credentials.read("tts.key").orEmpty()

    private fun loadSettings(): AiSettings {
        val loaded = (AiSettings.fromJson(model.storage.loadSettingsJson() ?: "") ?: AiSettings())
            .withMissingPresetDefaults()
        applySettings(loaded)
        return loaded
    }

    private fun applySettings(loaded: AiSettings) {
        // 卡堆口径：来源开关与偏好分类与设置联动
        model.store.enableAI = loaded.enableAI
        model.store.preferredCategories = loaded.preferredCategories.toSet()
        model.store.recompute()
    }

    fun currentApiKey(): String = apiKeySessionOverride ?: credentials.read("apiKey").orEmpty()

    fun saveSettings(updated: AiSettings, apiKey: String) {
        if (isSavingSettings) return
        isSavingSettings = true
        isSavingAiSettings = true
        aiSaveNotice = "正在保存配置…"

        viewModelScope.launch {
            val result = try {
                withContext(Dispatchers.IO) {
                    val settingsSaved = model.storage.saveSettingsJson(updated.toJson())
                    val credentialSaved = if (AiService.requiresKey(updated.baseURL) && apiKey.isNotBlank()) {
                        credentials.save(apiKey, "apiKey")
                    } else {
                        credentials.delete("apiKey")
                    }
                    SettingsSaveResult(settingsSaved, credentialSaved)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                SettingsSaveResult(settingsSaved = false, credentialsSaved = false)
            }

            settings = updated
            applySettings(updated)
            apiKeySessionOverride = if (result.credentialsSaved) {
                null
            } else {
                apiKey.takeIf { AiService.requiresKey(updated.baseURL) && it.isNotBlank() }.orEmpty()
            }
            version++
            schedulePersist()
            finishAiSettingsSave(result)
        }
    }

    fun clearAiSaveNotice() {
        aiSaveNotice = ""
    }

    fun clearSpeechSaveNotice() {
        speechSaveNotice = ""
    }

    private fun finishAiSettingsSave(result: SettingsSaveResult) {
        val succeeded = result.settingsSaved && result.credentialsSaved
        aiSaveSucceeded = succeeded
        aiSaveNotice = when {
            succeeded -> "配置已保存并生效 ✓"
            !result.credentialsSaved -> "配置已应用于当前会话，但凭据未能写入设备；重启后请检查服务密钥"
            else -> "配置已应用于当前会话，但设置未写入设备，请重试"
        }
        isSavingAiSettings = false
        isSavingSettings = false
    }

    private fun finishSpeechSettingsSave(result: SettingsSaveResult) {
        val succeeded = result.settingsSaved && result.credentialsSaved
        speechSaveSucceeded = succeeded
        speechSaveNotice = when {
            succeeded -> "语音配置已保存 ✓"
            !result.credentialsSaved -> "语音配置已应用于当前会话，但凭据未能写入设备；重启后请检查服务密钥"
            else -> "语音配置已应用于当前会话，但设置未写入设备，请重试"
        }
        isSavingSpeechSettings = false
        isSavingSettings = false
    }

    val currentPaperTheme: com.knowflick.app.ui.PaperTheme
        get() = com.knowflick.app.ui.PaperTheme.fromName(settings.paperTheme)

    fun setPaperTheme(theme: com.knowflick.app.ui.PaperTheme) {
        val updated = settings.copy(paperTheme = theme.name)
        model.storage.saveSettingsJson(updated.toJson())
        settings = updated
        version++
    }

    fun setSoundEffectsEnabled(enabled: Boolean) {
        val updated = settings.copy(soundEffectsEnabled = enabled)
        model.storage.saveSettingsJson(updated.toJson())
        settings = updated
        com.knowflick.app.ui.common.AudioEffectHelper.isEnabled = enabled
        version++
    }

    fun openSyncSheet() {
        syncLocalIp = SyncServer.getLocalIpAddress()
        showSyncSheet = true
    }

    fun closeSyncSheet() {
        // 关面板即取消进行中的同步：面板已关，静默跑完的请求既无人看结果，
        // restoreArchive 还会在用户不知情时改卡库（macOS 同步面板同款修复）
        lanSyncJob?.cancel()
        lanSyncJob = null
        showSyncSheet = false
    }

    fun setSyncServerEnabled(enabled: Boolean) {
        if (!enabled) {
            syncServer?.stop()
            syncServer = null
            isSyncServerRunning = false
            return
        }
        if (isSyncServerRunning) return

        // 异常回调需要比对「出事的是不是当前这台」：构造期引用尚未就绪，用局部持有者转接
        var startedServer: SyncServer? = null
        val server = SyncServer(
            accessCode = syncAccessCode,
            getCards = {
                withContext(Dispatchers.Main.immediate) { model.store.cards.toList() }
            },
            getTombstones = {
                withContext(Dispatchers.Main.immediate) { model.store.tombstones }
            },
            onReceiveCards = { incoming, tombstones ->
                withContext(Dispatchers.Main.immediate) {
                    // 墓碑合并语义（§4）：对端墓碑删本地旧卡并记表；本地墓碑抵抗对端旧卡
                    val result = model.store.restoreSyncPayload(incoming, tombstones)
                    version++
                    schedulePersist()
                    model.storage.saveTombstones(model.store.tombstones)
                    result
                }
            },
            onAbnormallyStopped = { error ->
                // accept 循环带病退出：UI 必须能感知「服务异常停止」，不能继续显示已启动
                viewModelScope.launch(Dispatchers.Main.immediate) {
                    if (syncServer === startedServer) syncServer = null
                    isSyncServerRunning = false
                    generateNotice = "局域网同步服务异常停止：${error.message ?: "未知原因"}"
                }
            },
        )
        startedServer = server
        server.start().fold(
            onSuccess = { port ->
                syncServer = server
                syncServerPort = port
                syncLocalIp = SyncServer.getLocalIpAddress()
                isSyncServerRunning = true
            },
            onFailure = { error ->
                server.stop()
                generateNotice = "同步服务启动失败：${error.message ?: "端口不可用"}"
                isSyncServerRunning = false
            },
        )
    }

    fun executeLanSync(target: String, onDone: (Result<SyncResult>) -> Unit) {
        // 新同步顶掉旧同步：避免两个请求并发写同一组状态（macOS 同款语义）
        lanSyncJob?.cancel()
        lanSyncJob = viewModelScope.launch {
            val localSnapshot = model.store.cards.toList()
            val result = SyncClient.executeBidirectionalSync(
                target = target,
                localCards = localSnapshot,
                localTombstones = model.store.tombstones,
                onApplyRemoteCards = { remote, tombstones ->
                    val merged = model.store.restoreSyncPayload(remote, tombstones)
                    version++
                    schedulePersist()
                    model.storage.saveTombstones(model.store.tombstones)
                    // B8 同步完成点 1：合并落库后强制落盘，消除 kill-app 丢数窗口
                    flushPending()
                    merged
                },
            )
            // B8 同步完成点 2：推送完成后再次强制落盘（拉取失败时快照未变，flush 为幂等兜底）
            flushPending()
            onDone(result)
        }
    }

    /** 同步结果的对端版本提示（协议 §2）：旧端/更新各一条文案，版本一致无提示。纯逻辑在 sync 包便于单测 */
    fun syncVersionHint(peerProtocolVersion: Int?): String? =
        com.knowflick.app.sync.syncVersionHint(peerProtocolVersion)

    /** 连通性测试：返回用户可读状态 */
    suspend fun testConnection(temp: AiSettings, apiKey: String): String {
        return try {
            aiService.ping(temp, apiKey)
            "连接成功，AI 服务可用"
        } catch (e: AiError) {
            e.message ?: "连接失败"
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            "网络错误：${e.message}"
        }
    }

    // ---------- 全局搜索与多维筛选 ----------

    private val searchEngine = KnowledgeSearchEngine()

    var showSearchSheet by mutableStateOf(false)
        private set

    var searchQuery by mutableStateOf("")
        private set

    var searchCategory by mutableStateOf<String?>("全部")
        private set

    var searchSource by mutableStateOf(SearchSourceFilter.ALL)
        private set

    var searchIntent by mutableStateOf<SwipeDirection?>(null)
        private set

    /** 最近搜索历史关键词列表（上限 8 条，LRU 顺序） */
    var searchHistory: List<String> by mutableStateOf(model.storage.loadSearchHistory())
        private set

    fun addSearchHistory(query: String) {
        val trimmed = query.trim()
        if (trimmed.isEmpty()) return
        val list = (listOf(trimmed) + searchHistory.filter { it != trimmed }).take(8)
        searchHistory = list
        viewModelScope.launch(Dispatchers.IO) {
            model.storage.saveSearchHistory(list)
        }
    }

    fun removeSearchHistory(query: String) {
        val list = searchHistory.filter { it != query }
        searchHistory = list
        viewModelScope.launch(Dispatchers.IO) {
            model.storage.saveSearchHistory(list)
        }
    }

    fun clearSearchHistory() {
        searchHistory = emptyList()
        viewModelScope.launch(Dispatchers.IO) {
            model.storage.saveSearchHistory(emptyList())
        }
    }

    fun openSearchSheet() {
        showSearchSheet = true
    }

    fun closeSearchSheet() {
        showSearchSheet = false
    }

    fun updateSearchQuery(query: String) {
        searchQuery = query
    }

    fun updateSearchCategory(category: String?) {
        searchCategory = category
    }

    fun updateSearchSource(source: SearchSourceFilter) {
        searchSource = source
    }

    fun updateSearchIntent(intent: SwipeDirection?) {
        searchIntent = intent
    }

    fun clearSearchFilters() {
        searchQuery = ""
        searchCategory = "全部"
        searchSource = SearchSourceFilter.ALL
        searchIntent = null
    }

    /** 响应式获取当前搜索结果列表 */
    fun getSearchResults(): List<SearchResultItem> {
        val q = searchQuery
        return searchEngine.search(
            query = q,
            category = searchCategory,
            source = searchSource,
            intent = searchIntent,
            cards = model.store.cards,
        )
    }

    /** 搜索结果置顶到卡堆顶并即时持久化 */
    fun promoteCardToDeck(card: KnowledgeCard) {
        model.store.promoteToDeckTop(card)
        version++
        schedulePersist()
    }

    /** 备份与导出 Sheet 开关 */
    var showBackupExportSheet by mutableStateOf(false)
        private set

    fun openBackupExport() {
        showBackupExportSheet = true
    }

    fun closeBackupExport() {
        showBackupExportSheet = false
    }

    /** 导入归档文件探测结果预览（null = 未在预览） */
    var importPreview by mutableStateOf<com.knowflick.app.domain.ArchivePreview?>(null)
        private set

    var isInspectingArchive by mutableStateOf(false)
        private set

    /** 从 JSON 归档恢复卡片（逐卡挽救；保留收藏、历史、来源与复习进度） */
    fun importFromJson(text: String) {
        val imported = com.knowflick.app.data.CardFileIO.decodeListSalvaging(text)
        applyImportedCards(imported)
    }

    /** 文件读取和探测放到 IO 线程，智能识别 ZIP 备份包与 JSON 镜像并生成预览。 */
    fun importFromUri(uri: Uri) {
        viewModelScope.launch {
            isInspectingArchive = true
            generateNotice = "正在解析归档文件…"
            val result = withContext(Dispatchers.IO) {
                com.knowflick.app.data.AndroidArchiveReader.inspectArchive(getApplication(), uri)
            }
            isInspectingArchive = false
            result.fold(
                onSuccess = { preview ->
                    generateNotice = null
                    importPreview = preview
                },
                onFailure = { err ->
                    generateNotice = "归档读取失败: ${err.message ?: "未知异常"}"
                },
            )
        }
    }

    /**
     * 应用恢复策略将归档载入卡库并持久化保存
     */
    fun applyArchiveRestore(
        preview: com.knowflick.app.domain.ArchivePreview,
        strategy: com.knowflick.app.domain.RestoreStrategy,
    ) {
        viewModelScope.launch {
            val result = withContext(Dispatchers.IO) {
                com.knowflick.app.data.ArchiveImportManager.applyRestore(model.store, preview, strategy)
            }
            // 跨模块后 ArchivePreview 的公开属性不再允许 smart cast（Kotlin 跨模块限制），
            // 先落局部变量——与 :domain 迁移时 CardStore 的处理同一原因。
            val archivedSettings = preview.settingsJson
            if (strategy == com.knowflick.app.domain.RestoreStrategy.OVERWRITE && archivedSettings != null) {
                val loadedSettings = AiSettings.fromJson(archivedSettings)
                if (loadedSettings != null) {
                    settings = loadedSettings
                    applySettings(loadedSettings)
                    model.storage.saveSettingsJson(loadedSettings.toJson())
                }
            }
            generateNotice = when (strategy) {
                com.knowflick.app.domain.RestoreStrategy.MERGE -> {
                    "已增量恢复：${result.accepted} 张（新增 ${result.added}，更新 ${result.restored}）✓"
                }
                com.knowflick.app.domain.RestoreStrategy.OVERWRITE -> {
                    "已全量覆盖恢复：${preview.totalCards} 张卡片 ✓"
                }
            }
            version++
            schedulePersist()
            importPreview = null
        }
    }

    fun dismissImportPreview() {
        importPreview = null
    }

    private fun applyImportedCards(imported: List<com.knowflick.app.domain.KnowledgeCard>) {
        if (imported.isEmpty()) {
            generateNotice = "无法解析该文件，格式与 KnowFlick 卡片结构不匹配"
            return
        }
        val result = model.store.restoreArchive(imported, insertNewAtTop = true)
        generateNotice = when {
            result.accepted == 0 -> "归档中没有可导入的卡片"
            result.restored > 0 && result.added > 0 -> "已恢复 ${result.restored} 张，新增 ${result.added} 张 ✓"
            result.restored > 0 -> "已恢复 ${result.restored} 张卡片及学习进度 ✓"
            else -> "已导入 ${result.added} 张卡片 ✓"
        }
        version++
        schedulePersist()
    }

    /** AI 生成 count 张新卡并置顶插入（AI 不可用/未配置时静默返回提示） */
    fun generateNewCards(count: Int = 3, topic: String? = null) {
        if (isGenerating) return
        val current = settings
        if (!current.isConfigured) {
            generateNotice = "请先在设置里配置 AI 服务"
            return
        }
        isGenerating = true
        generateNotice = null
        viewModelScope.launch {
            try {
                val cards = aiService.generateCards(
                    settings = current,
                    apiKey = currentApiKey(),
                    count = count,
                    excludeHeadlines = model.store.cards.map { it.headline },
                    topic = topic,
                )
                mutate { model.store.addCards(cards, insertAtTop = true) }
                generateNotice = "已生成 ${cards.size} 张新知识 ✓"
            } catch (e: CancellationException) {
                throw e
            } catch (e: AiError) {
                generateNotice = e.message
            } catch (e: Exception) {
                generateNotice = "网络错误：${e.message}"
            } finally {
                isGenerating = false
            }
        }
    }

    // ---------- 网页剪藏 ----------
    // 三步交互在共享 `ClipSheet` 里。这里只提供打开面板、AI 提炼和确认后的入库。

    var showClipSheet by mutableStateOf(false)
        private set

    /** 分享进来的原始文本。面板打开时若非空会自动抓取一次。 */
    var clipSeed by mutableStateOf("")
        private set

    fun openClipSheet(sharedText: String? = null) {
        clipSeed = sharedText.orEmpty()
        showClipSheet = true
    }

    fun closeClipSheet() {
        showClipSheet = false
        clipSeed = ""
    }

    suspend fun transformClipNote(note: String): List<KnowledgeCard> {
        if (!settings.isConfigured) error("请先在设置里配置 AI 服务")
        return aiService.transformNoteToCards(
            settings = settings,
            apiKey = currentApiKey(),
            note = note,
        )
    }

    /** 确认导入选中的卡片。返回给面板展示的结果文案。 */
    fun importClippedCards(cards: List<KnowledgeCard>, insertAtTop: Boolean): String {
        var added = 0
        mutate { added = model.store.addCards(cards, insertAtTop = insertAtTop) }
        val skipped = cards.size - added
        return "导入完成：新增 $added 张，跳过重复卡 $skipped 张。"
    }

    var showNotesImport by mutableStateOf(false)
        private set
    var notesFileName by mutableStateOf<String?>(null)
        private set
    var notesFileText by mutableStateOf<String?>(null)
        private set
    var showHelp by mutableStateOf(false)
        private set

    fun openNotesImport() {
        showNotesImport = true
    }

    fun closeNotesImport() {
        showNotesImport = false
        notesFileName = null
        notesFileText = null
    }

    fun acceptNotesFile(name: String, text: String) {
        notesFileName = name
        notesFileText = text
    }

    // ---------- 笔记（P3-5.1 读 + P3-5.2 本地编辑）----------
    // 与上面的「笔记导入」是**两条路径**：那边把内容拆成卡片，这边保留原文并可续写。
    // 混用会让用户写的东西被当成学习条目，所以分开两个状态。

    /**
     * 笔记的本机存储：与卡库同一个 store 目录，但**单独一个文件**。
     * 笔记与卡片的修订语义完全不同（卡片按 FSRS 演进，笔记按修订号追加），
     * 合进 cards.json 会让两边的写入互相牵制。
     */
    private val noteStorage = com.knowflick.app.data.NoteStorage(
        File(application.filesDir, "store"),
        com.knowflick.app.data.SqliteNoteBackend(application, File(application.filesDir, "store")),
    )
    private val noteOfflineOutbox = com.knowflick.app.data.SqliteNoteOfflineOutbox(application, File(application.filesDir, "store"))
    var noteReachability: NoteReachability = NoteReachability.AlwaysOnline

    /** 同步配置（WebDAV 地址与账号）；密码进凭据存储，不进这里。 */
    private val syncConfigStore = com.knowflick.app.data.SqliteSyncConfigStore(application, File(application.filesDir, "store"))
    private val syncStateStore = com.knowflick.app.data.SqliteSyncStateStore(application, File(application.filesDir, "store"))
    private val syncExtrasStore = com.knowflick.app.data.SqliteSyncExtrasStore(application, File(application.filesDir, "store"))

    /** 冲突副本：拉取时判定为冲突的远端内容落在这里，等人处理。 */
    private val syncConflictStore = com.knowflick.app.data.SqliteSyncConflictStore(application, File(application.filesDir, "store"))
    /** 冲突处理：三种方式都要真的改内容，不能只标记（见 SyncConflictResolver）。 */
    private val syncConflictResolver by lazy {
        com.knowflick.app.data.SyncConflictResolver(syncConflictStore, noteStorage, syncStateStore)
    }

    /** 从桌面同步来的扩展实体只读缓存（题目/信息流收藏/目标/产物/碎片/转写）。 */
    var syncExtras by mutableStateOf<List<com.knowflick.app.data.SyncExtrasStore.Item>>(emptyList())
        private set
    var syncExtrasError by mutableStateOf<String?>(null)
        private set

    fun loadSyncExtras() {
        syncExtrasStore.load().fold(
            onSuccess = {
                syncExtras = it
                syncExtrasError = null
            },
            onFailure = { syncExtrasError = it.message ?: com.knowflick.app.data.SyncExtrasStore.CORRUPT_MESSAGE },
        )
    }

    /** 可用的同步回退点（文件名，从新到旧）；界面据此给用户「回到同步前」的入口。 */
    var syncSnapshots by mutableStateOf<List<String>>(emptyList())
        private set

    /** 待处理的冲突；界面据此显示条数与每条的三个按钮。 */
    var syncConflicts by mutableStateOf<List<com.knowflick.app.data.SyncConflictStore.Conflict>>(emptyList())
        private set

    /** 读冲突列表失败时的原因（读不出来不能显示成「没有冲突」）。 */
    var syncConflictsError by mutableStateOf<String?>(null)
        private set

    /** 同步配置（地址、账号）。界面读它显示当前配置。 */
    var syncConfig by mutableStateOf(com.knowflick.app.data.SyncConfigStore.Config())
        private set

    /** 是否已保存同步加密口令（界面据此显示「通道已开启端到端加密」）。 */
    var syncEncryptionEnabled by mutableStateOf(false)
        private set

    /** 同步回执：上一次同步做了什么。null = 还没同步过。 */
    var syncNotice by mutableStateOf<String?>(null)
        private set

    /** 同步正在进行（界面据此禁用按钮）。 */
    var syncBusy by mutableStateOf(false)
        private set

    var showNoteList by mutableStateOf(false)
        private set
    var noteList by mutableStateOf<List<com.knowflick.app.domain.NoteView>>(emptyList())
        private set
    /** 本次导入无法解析的条数：界面必须显示，不能静默丢弃。 */
    var noteListSkipped by mutableStateOf(0)
        private set
    var noteListError by mutableStateOf<String?>(null)
        private set

    /** 上一次导入的回执（新导入 / 保留本地 / 已在本地各多少篇）。null = 本次会话还没导入过。 */
    var noteImportNotice by mutableStateOf<String?>(null)
        private set

    /** 当前打开的详情笔记（null = 停在列表）。 */
    var openNote by mutableStateOf<com.knowflick.app.domain.NoteView?>(null)
        private set

    fun openNoteList() {
        showNoteList = true
        // 打开列表时读一次同步配置：界面要显示当前填的地址与账号。
        loadSyncConfig()
        // 每次打开列表都重读冲突：冲突可能在后台同步里新增，
        // 只在启动时读一次的话，用户会对着过期的「没有冲突」继续干活。
        refreshSyncConflicts()
        // 回退点同理：同步一次就多一份，不重读就看不到最新的那份。
        refreshSyncSnapshots()
        reloadNotes()
    }

    fun openNoteDetail(note: com.knowflick.app.domain.NoteView) {
        openNote = note
    }

    fun backToNoteList() {
        openNote = null
    }

    fun closeNoteList() {
        showNoteList = false
        openNote = null
        noteListError = null
        noteImportNotice = null
    }

    /**
     * 从本机存储重读笔记列表。
     *
     * 放在 IO 线程：一篇正文可能几十万字，主线程读会卡首帧。
     * 读失败时把原因放进 [noteListError]——界面显示它，而不是显示一个空列表
     * （空列表会让用户以为笔记丢了）。
     */
    /**
     * 把本机笔记编成桌面能读回的两份文本（P3-5.3 之前的必要一环）。
     *
     * 为什么放在 ViewModel 而不是界面里：界面拿不到 noteStorage（私有），
     * 而导出需要的正是「当前态 + 全部修订」这一个一致快照。
     *
     * 返回 null 表示读不出来（库损坏）——界面据此提示，而不是导出一份空包
     * 让用户以为自己的笔记没了。
     */
    suspend fun exportNotesForDesktop(): com.knowflick.app.data.NoteExport.Bundle? {
        val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
        if (snapshot.error != null) {
            noteExportNotice = snapshot.error
            return null
        }
        val bundle = com.knowflick.app.data.NoteExport.encode(snapshot.notes, snapshot.revisions)
        // 警告一路带到界面：缺当前修订的历史行会让桌面拒绝恢复，
        // 与其到那边才发现，不如导出的当下就说清。
        noteExportNotice = bundle.warning
        return bundle
    }

    /** 界面写盘失败时回填回执：不能让「点了导出但没写成」看起来像成功。 */
    fun recordNoteExportFailure(message: String?) {
        noteExportNotice = message
    }

    /** 导出回执（成功条数或失败原因），界面显示它而不是只弹一个「完成」。 */
    var noteExportNotice by mutableStateOf<String?>(null)
        private set

    /** 待回传篇数；-1 表示队列读不出来（界面要报错，不能显示成 0）。 */
    var pendingDesktopSyncCount by mutableIntStateOf(0)
        private set
    var pendingDesktopSyncError by mutableStateOf<String?>(null)
        private set

    /** 同步失败时把原因写进回执——界面只读一个地方，不用分别处理两套状态。 */
    /**
     * 把一条笔记相关的提示显示在笔记列表上（恢复失败、导出失败等）。
     *
     * 单独一个入口而不是复用 [recordSyncFailure]：同步回执显示在同步面板里，
     * 用户在看回收站时看不到它——错误提示必须出现在用户当时所在的那一屏。
     */
    fun recordNoteNotice(message: String) {
        noteExportNotice = message
    }

    fun recordSyncFailure(message: String) {
        syncNotice = message
    }

    /** 读同步配置；损坏要报错而不是显示成「未配置」。 */
    fun loadSyncConfig() {
        syncConfigStore.load().fold(
            onSuccess = { syncConfig = it },
            onFailure = { syncNotice = it.message ?: "读取同步配置失败" },
        )
        syncEncryptionEnabled = credentials.read(com.knowflick.app.data.SyncConfigStore.PASSPHRASE_ACCOUNT)?.isNotEmpty() == true
    }

    /**
     * 保存同步配置。密码走凭据存储（Keystore），地址与账号进普通文件。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     */
    suspend fun saveSyncConfig(
        baseUrl: String,
        username: String,
        password: String,
        passphrase: String = "",
    ): String? {
        if (baseUrl.isBlank()) return "请填写同步地址"
        val saved = syncConfigStore.save(
            com.knowflick.app.data.SyncConfigStore.Config(
                baseUrl = baseUrl.trim(),
                username = username.trim(),
                deviceId = syncConfig.deviceId.ifBlank { generateDeviceId() },
            ),
        ).exceptionOrNull()?.message
        if (saved != null) return saved
        // 密码留空表示「不改密码」，不覆盖已存的。
        if (password.isNotEmpty()) {
            val ok = credentials.save(password, com.knowflick.app.data.SyncConfigStore.PASSWORD_ACCOUNT)
            if (!ok) return "同步密码保存失败；请重试一次。"
        }
        // 加密口令同样留空表示不改；独立凭据保存，不进配置或导出。
        if (passphrase.isNotEmpty()) {
            val ok = credentials.save(passphrase, com.knowflick.app.data.SyncConfigStore.PASSPHRASE_ACCOUNT)
            if (!ok) return "同步加密口令保存失败；请重试一次（口令不会以明文落配置）。"
        }
        loadSyncConfig()
        return null
    }

    /** 关闭同步通道加密：删除已存加密口令（下次同步回到明文通道）。 */
    suspend fun clearSyncEncryption(): String? {
        if (!credentials.delete(com.knowflick.app.data.SyncConfigStore.PASSPHRASE_ACCOUNT)) {
            return "关闭同步加密失败；请重试一次。"
        }
        syncEncryptionEnabled = false
        return null
    }

    /** 本机设备标识：同步分片要带它，两端才能分辨「谁写的」。 */
    private fun generateDeviceId(): String =
        "device-" + java.util.UUID.randomUUID().toString().replace("-", "").take(12)

    /**
     * 跑一次同步：先推后拉。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     * 界面据此显示回执——「同步成功」要带出推了多少、拉了多少。
     */
    suspend fun runNoteSync(): String? {
        val config = syncConfig
        if (!config.isConfigured) return "还没有配置同步地址"
        val password = credentials.read(com.knowflick.app.data.SyncConfigStore.PASSWORD_ACCOUNT)
            ?: return "还没有保存同步密码"
        syncBusy = true
        try {
            val adapter = com.knowflick.app.data.WebDavSyncAdapter(config.baseUrl, config.username, password)
            val passphrase = credentials.read(com.knowflick.app.data.SyncConfigStore.PASSPHRASE_ACCOUNT).orEmpty()
            val engine = com.knowflick.app.data.SyncEngine(
                adapter = adapter,
                state = syncStateStore,
                device = config.deviceId.ifBlank { generateDeviceId() },
                storage = noteStorage,
                conflictStore = syncConflictStore,
                passphrase = passphrase,
                extrasStore = syncExtrasStore,
            )
            val notes = noteStorage.snapshot().notes
            loadPractice()
            val localQuestions = if (practiceLoadFailed) emptyList() else practiceSnapshot.questions
            val localAttempts = if (practiceLoadFailed) emptyList() else practiceSnapshot.attempts
            val pushResult = engine.pushV2(notes, questions = localQuestions, attempts = localAttempts)
            val pushError = pushResult.exceptionOrNull()?.message
            if (pushError != null) return "推送失败：$pushError"
            val pullResult = engine.pull(notes)
            val pullError = pullResult.exceptionOrNull()?.message
            if (pullError != null) return "拉取失败：$pullError"
            // 拉取可能改了本机笔记，要重读列表。
            val snapshot = noteStorage.snapshot()
            noteList = snapshot.notes
            val push = pushResult.getOrThrow()
            val pull = pullResult.getOrThrow()
            syncNotice = "同步完成：推出 ${push.uploaded} 份，拉回 ${pull.applied} 份" +
                (if (passphrase.isNotEmpty()) "（端到端加密）" else "（明文通道）") +
                (if (pull.conflicts > 0) "，${pull.conflicts} 条冲突待人工合并。" else "。")
            refreshSyncConflicts()
            loadSyncExtras()
            return null
        } finally {
            syncBusy = false
        }
    }

    /**
     * 把一段录音发往用户自配的 OpenAI 兼容端点转写（`/audio/transcriptions`）。
     * 返回转写文本；失败原因按中文提示交给界面展示。
     */
    suspend fun transcribeRecording(name: String, audio: ByteArray): Result<String> {
        val current = settings
        if (!current.isConfigured) {
            return Result.failure(IllegalStateException("请先在 AI 服务设置里配置端点与模型"))
        }
        return try {
            Result.success(aiService.transcribeAudio(current, currentApiKey(), name, audio))
        } catch (error: Exception) {
            Result.failure(IllegalStateException(error.message ?: "录音转写失败"))
        }
    }

    /**
     * 重读待处理冲突。
     *
     * 读失败时把原因带出去而不是留空列表：空列表会被界面显示成「没有冲突」，
     * 而实际是冲突记录读不出来——用户以为没事，远端那份内容却已无人处理。
     */
    fun refreshSyncConflicts() {
        syncConflictStore.load().fold(
            onSuccess = {
                syncConflicts = it
                syncConflictsError = null
            },
            onFailure = {
                syncConflicts = emptyList()
                syncConflictsError = it.message
            },
        )
    }

    /** 刷新可用的同步回退点列表。 */
    fun refreshSyncSnapshots() {
        syncSnapshots = noteStorage.listSyncSnapshots()
    }

    /**
     * 从某个同步回退点恢复笔记。
     *
     * 恢复是**整库回退**：它把回退点那一刻的笔记与历史整体换回来，
     * 回退点之后本机做的改动会一起没了。所以只能由用户明确点，
     * 同步流程绝不自动触发。
     *
     * 恢复完要重读列表与当前笔记，否则界面还显示旧内容。
     */
    suspend fun restoreSyncSnapshot(name: String): String? {
        val error = withContext(Dispatchers.IO) { noteStorage.restoreSyncSnapshot(name) }
        if (error != null) return error
        refreshSyncSnapshots()
        val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
        noteList = snapshot.notes
        noteListError = snapshot.error
        val openId = openNote?.id
        openNote = if (openId == null) null else snapshot.notes.firstOrNull { it.id == openId }
        noteExportNotice = "已回退到同步前的状态；回退点之后的本机改动已不在。"
        return null
    }

    /**
     * 处理一条冲突。返回 null 表示成功，否则是可展示的失败原因。
     *
     * 三种方式都由 [com.knowflick.app.data.SyncConflictResolver] 真的改内容：
     * 只标记不落内容的话，冲突从列表消失、用户以为处理完了，内容其实没变。
     */
    suspend fun resolveSyncConflict(
        conflict: com.knowflick.app.data.SyncConflictStore.Conflict,
        resolution: com.knowflick.app.data.SyncConflictResolver.Resolution,
        mergedTitle: String? = null,
        mergedBody: String? = null,
    ): String? {
        val error = withContext(Dispatchers.IO) {
            syncConflictResolver.resolve(conflict, resolution, mergedTitle, mergedBody)
        }
        if (error != null) return error
        refreshSyncConflicts()
        // 内容可能变了（采用远端 / 已合并），列表与打开的详情都要重读。
        val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
        noteList = snapshot.notes
        noteListError = snapshot.error
        val openId = openNote?.id
        openNote = if (openId == null) null else snapshot.notes.firstOrNull { it.id == openId }
        return null
    }

    private fun refreshPendingDesktopSync() {
        pendingDesktopSyncCount = noteOfflineOutbox.countOrError()
        pendingDesktopSyncError = if (pendingDesktopSyncCount < 0) {
            com.knowflick.app.data.NoteOfflineOutbox.CORRUPT_MESSAGE
        } else null
    }

    /** 供列表提示：离线保存的改动待导出，不是自动合并。 */
    fun pendingDesktopSyncHint(): String? {
        pendingDesktopSyncError?.let { return it }
        val n = pendingDesktopSyncCount
        if (n <= 0) return null
        val online = noteReachability.isOnline()
        return if (online) {
            "有 " + n + " 篇在离线时改过，请用「导出给桌面」回传（不会自动同步）。"
        } else {
            "当前离线，已本地保存 " + n + " 篇改动；联网后请导出给桌面。"
        }
    }

    fun onDesktopExportSucceeded() {
        noteOfflineOutbox.clear()
        refreshPendingDesktopSync()
        noteExportNotice = "已导出并清空待回传队列。"
    }

    private fun reloadNotes() {
        viewModelScope.launch {
            val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
            noteList = snapshot.notes
            noteListError = snapshot.error
            refreshPendingDesktopSync()
        }
    }

    /**
     * 导入 notes.json：解析 → 合并进本机存储 → 重读列表。
     *
     * 与 P3-5.1 的区别是**落盘**：以前只把解析结果放进内存，重启就没了。
     * 合并规则见 NoteMerge：本地已有且内容不同的笔记一律保留本地，
     * 不静默覆盖用户已经改过的字。
     */
    fun acceptNoteFile(name: String, text: String) {
        // 判断逻辑抽到 NoteListLoader（纯函数、可单测）；ViewModel 只负责搬运状态。
        val outcome = com.knowflick.app.data.NoteListLoader.load(name, text)
        noteListSkipped = outcome.skipped
        if (outcome.notes.isEmpty()) {
            // 解析失败 / 空文件：如实报错，不写库。
            noteListError = outcome.error
            showNoteList = true
            return
        }
        viewModelScope.launch {
            val result = withContext(Dispatchers.IO) {
                noteStorage.importNotes(outcome.notes, System.currentTimeMillis())
            }
            val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
            noteList = snapshot.notes
            noteListError = result.error ?: snapshot.error
            noteImportNotice = describeNoteImport(result)
            showNoteList = true
        }
    }

    /** 导入回执文案：三类计数分开说，用户才知道「哪几篇没进来」。 */
    private fun describeNoteImport(
        result: com.knowflick.app.data.NoteStorage.ImportResult,
    ): String {
        result.error?.let { return it }
        val parts = mutableListOf("新导入 " + result.added + " 篇")
        if (result.keptLocal > 0) parts += "保留本地改动 " + result.keptLocal + " 篇"
        if (result.unchanged > 0) parts += "已在本地 " + result.unchanged + " 篇"
        return parts.joinToString("，") + "。"
    }

    /**
     * 保存正在编辑的笔记（P3-5.2）。
     *
     * 与桌面同一条修订语义：基修订号必须等于当前修订号，否则拒绝并带回当前值——
     * 旧草稿绝不静默覆盖。成功后刷新列表与打开的详情：两者都是 Compose 状态，
     * 必须在主线程写（[withContext] 返回后即回到调用方的主线程上下文）。
     */
    suspend fun saveNote(
        baseRevision: Long,
        title: String,
        bodyMd: String,
    ): com.knowflick.app.domain.NoteSaveOutcome {
        val current = openNote ?: return com.knowflick.app.domain.NoteSaveOutcome.Missing("")
        val outcome = withContext(Dispatchers.IO) {
            noteStorage.applyEdit(
                noteId = current.id,
                baseRevision = baseRevision,
                title = title,
                bodyMd = bodyMd,
                now = System.currentTimeMillis(),
            )
        }
        if (outcome is com.knowflick.app.domain.NoteSaveOutcome.Saved) {
            // 本地改动一律标脏：同步推送靠的是这个标记，不看网络状态。
            // （只看离线的话，联网状态下保存的改动永远不会被推出去。）
            withContext(Dispatchers.IO) { syncStateStore.touch("note", current.id, com.knowflick.app.data.SyncStateStore.TombstoneUpdate.KEEP) }
            if (!noteReachability.isOnline()) {
                // 离线时另记一条「待导出」：同步通道还没配好时，用户靠导出回传。
                val queued = withContext(Dispatchers.IO) { noteOfflineOutbox.markDirty(current.id) }
                refreshPendingDesktopSync()
                // 队列写不进去也要说：笔记本身已落盘，但「待回传」这条线索丢了。
                if (!queued) noteExportNotice = "笔记已保存，但待回传队列写入失败；导出前请重试一次。"
            }
            val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
            noteList = snapshot.notes
            // 详情换成落盘后的那一份：修订号与 updatedAt 都变了，
            // 继续用旧对象会让界面显示「修订 N」而库里已经是 N+1。
            openNote = snapshot.notes.firstOrNull { it.id == current.id } ?: outcome.note
        }
        return outcome
    }

    /**
     * 把当前打开的笔记删进回收站（P3-5.3 墓碑的产生点）。
     *
     * 两件事必须一起做，而且用**同一个 now**：
     *  - 内容侧：`NoteStorage.deleteNote` 写 is_deleted / deleted_at；
     *  - 同步侧：`SyncStateStore.touch(deletedAt=now)` 推进版本并记墓碑。
     * 只做前者的话，删除永远不会被推到另一端（这正是桌面踩过的坑，见 P3-1.4）。
     *
     * 返回 null 表示成功，否则是可展示的失败原因。
     */
    suspend fun deleteOpenNote(): String? {
        val current = openNote ?: return "没有打开的笔记"
        val now = System.currentTimeMillis()
        val error = withContext(Dispatchers.IO) {
            noteStorage.deleteNote(current.id, now)?.let { return@withContext it }
            syncStateStore.touch("note", current.id, com.knowflick.app.data.SyncStateStore.TombstoneUpdate.SET(now)).exceptionOrNull()
                ?.let { "笔记已进回收站，但同步状态没写上：${it.message}" }
        }
        if (error != null) return error
        afterNoteMutation()
        noteExportNotice = "已移入回收站；下次同步会把它标成已删除。"
        return null
    }

    /**
     * 从回收站恢复一篇笔记：清删除态，并推进同步版本把墓碑撤销掉。
     *
     * 版本仍要推进（`touch` 不传 deletedAt 即清空）：
     * 否则另一端看到「同一个版本但墓碑没了」，无法判断该不该跟着恢复。
     */
    suspend fun restoreNote(noteId: String): String? {
        val now = System.currentTimeMillis()
        val error = withContext(Dispatchers.IO) {
            noteStorage.restoreNote(noteId, now)?.let { return@withContext it }
            syncStateStore.touch("note", noteId, com.knowflick.app.data.SyncStateStore.TombstoneUpdate.CLEAR).exceptionOrNull()
                ?.let { "笔记已恢复，但同步状态没写上：${it.message}" }
        }
        if (error != null) return error
        afterNoteMutation()
        noteExportNotice = "已恢复；下次同步会撤销它的删除标记。"
        return null
    }

    /**
     * 把一条同步内容保存成本地笔记（信息流收藏/笔记碎片/产物/转写），并标脏供同步回桌面。
     * 返回 null 表示成功，否则是可展示的原因。
     */
    suspend fun saveSyncedExtraAsNote(item: com.knowflick.app.data.SyncExtrasStore.Item): String? {
        val draft = com.knowflick.app.data.SyncExtrasStore.toNoteDraft(item)
            ?: return "这类同步内容暂不支持保存为笔记"
        val now = System.currentTimeMillis()
        val note = com.knowflick.app.domain.NoteView(
            id = draft.id,
            title = draft.title,
            bodyMd = draft.bodyMd,
            currentRevision = 1,
            createdAt = now,
            updatedAt = now,
        )
        val result = withContext(Dispatchers.IO) { noteStorage.importNotes(listOf(note), now) }
        result.error?.let { return it }
        if (result.added == 0) return "这篇内容已经在本地笔记里了（保留本地内容）"
        // 新建的笔记必须标脏，否则这台机器上保存的东西不会被推到桌面。
        withContext(Dispatchers.IO) {
            syncStateStore.touch("note", note.id, com.knowflick.app.data.SyncStateStore.TombstoneUpdate.KEEP)
        }
        afterNoteMutation()
        return null
    }

    /** 笔记内容改过之后的统一收尾：重读列表、刷新打开的那一篇。 */
    private suspend fun afterNoteMutation() {
        val snapshot = withContext(Dispatchers.IO) { noteStorage.snapshot() }
        noteList = snapshot.notes
        noteListError = snapshot.error
        val openId = openNote?.id
        openNote = if (openId == null) null else snapshot.notes.firstOrNull { it.id == openId }
        refreshPendingDesktopSync()
    }

    fun openHelp() {
        showHelp = true
    }

    fun closeHelp() {
        showHelp = false
    }

    // ---------- 卡片 AI 伴学与深度追问 ----------

    // 会话状态、流式任务与持久化时序已移入 ChatStateHolder；以下均为转发（UI 与测试零改动）。

    /** 打开某张卡片的追问面板（对齐 macOS openChat 契约） */
    fun openChat(card: KnowledgeCard) = chat.openChat(card)

    /** 关闭追问面板 */
    fun closeChat() = chat.closeChat()

    /** 发送追问消息并启动流式接收 */
    fun sendChatMessage(prompt: String) = chat.sendChatMessage(prompt)

    /** 终止当前流式生成（保留已生成的部分回复） */
    fun cancelChatStreaming() = chat.cancelStreaming()

    /** 清空当前卡片的追问历史 */
    fun clearCurrentChatSession() = chat.clearCurrentSession()

    /** 将助手追问回复提炼为新卡片并插入卡堆（置顶） */
    fun deriveAndSaveCardFromChat(messageId: String, content: String, parentCard: KnowledgeCard): KnowledgeCard {
        val newCard = com.knowflick.app.ai.CardChatInsightDeriver.deriveCard(content, parentCard)
        chat.markMessageSaved(messageId)
        mutate { model.store.addCards(listOf(newCard), insertAtTop = true) }
        return newCard
    }

    /** 导出当前卡片的追问对话为 Markdown */
    fun exportCurrentChatMarkdown(): String? {
        val session = currentChatSession ?: return null
        val card = activeChatCard ?: return null
        if (session.messages.isEmpty()) return null
        return com.knowflick.app.ai.CardChatInsightDeriver.exportMarkdown(session, card)
    }

    // ---------- 知识测验 ----------
    // 编排在共享的 QuizCycle 里（桌面端复用同一份）；这里只做「同步 Compose 状态 + 推进 version + 落盘」。

    /** 开始/刷新测验：到期复习优先，其后收藏与历史，单轮 10 张 */
    fun startQuiz(category: String? = null) {
        quizCycle.start(today = java.time.LocalDate.now(), category = category)
        syncQuizSession()
        version++
    }

    /** 开始纯到期复习：以到期队列为准，最多 10 张 */
    fun startDueReview() {
        quizCycle.startDueReview(today = java.time.LocalDate.now())
        syncQuizSession()
        version++
    }

    /** 针对性弱项重测：提取上一轮中评分不为熟练掌握（FORGOT/HESITANT）的卡片进行即时巩固 */
    fun retestWeakCards(ratings: Map<String, com.knowflick.app.domain.QuizRating>) {
        quizCycle.retestWeak(ratings)
        syncQuizSession()
        version++
    }

    /** 再测一组：剔除本轮已评卡，剩余不足则回到全部（与 macOS 到期队列刷新同精神） */
    fun nextQuizRound() {
        quizCycle.nextRound(today = java.time.LocalDate.now())
        syncQuizSession()
        version++
    }

    // ---------- 智能间隔复习与专属复习卡堆模式 ----------

    var isReviewDeckMode by mutableStateOf(false)
        private set

    var reviewQueue by mutableStateOf<List<KnowledgeCard>>(emptyList())
        private set

    var reviewSessionCount by mutableStateOf(0)
        private set

    var reviewInitialTotal by mutableStateOf(0)
        private set

    /**
     * 今日待复习卡片总数（到期复习队列）。
     *
     * 到期计划构造是全库三遍扫描（时区换数 + 掌握度 + 排序，O(n log n)），而该 getter
     * 每次重组都会被读；按 (version, LocalDate) 记忆化，version 推进纪律与卡堆重组同源。
     */
    private val duePlanMemo = VersionedMemo { today ->
        com.knowflick.app.domain.LearningPlan(model.store.cards, today)
    }

    val dueCardsCount: Int
        get() = duePlanMemo.get(version).due.size

    /** 开启专属复习卡堆模式 */
    fun enterReviewDeckMode() {
        val due = duePlanMemo.get(version).due
        reviewQueue = due
        reviewInitialTotal = due.size
        reviewSessionCount = 0
        isReviewDeckMode = true
        version++
    }

    /** 退出专属复习卡堆模式 */
    fun exitReviewDeckMode() {
        isReviewDeckMode = false
        reviewQueue = emptyList()
        version++
    }

    /** 切换专属复习卡堆模式 */
    fun toggleReviewDeckMode() {
        if (isReviewDeckMode) {
            exitReviewDeckMode()
        } else {
            enterReviewDeckMode()
        }
    }

    /** 专属复习卡堆提交评分（驱动 SM-2 间隔演进、简易度更新与留存率计算） */
    fun submitReviewRating(card: KnowledgeCard, rating: com.knowflick.app.domain.spaced.SpacedRating) {
        val result = com.knowflick.app.domain.spaced.SpacedRepetitionEngine.calculate(card, rating)
        model.store.recordReviewResult(card.id, result)
        reviewQueue = reviewQueue.filter { it.id != card.id }
        reviewSessionCount++
        version++
        schedulePersist()
    }

    /** 提交测验评分：驱动 SM-2 间隔演进并记账，到期队列随之刷新（编排在共享 QuizCycle） */
    fun rateQuiz(rating: com.knowflick.app.domain.QuizRating) {
        if (!quizCycle.rate(rating)) return
        syncQuizSession()
        version++
        schedulePersist()
    }

    fun exitQuiz() {
        quizCycle.exit()
        syncQuizSession()
        version++
    }

    /** 意图操作统一入口：执行动作 + 重组 + 节流落盘 */
    fun mutate(action: () -> Unit) {
        action()
        version++
        schedulePersist()
    }

    /** 是否可撤销上一次刷卡（与 macOS ⌘Z 同一语义：只还原浏览意图，不动收藏） */
    val canUndoLastSwipe: Boolean get() = model.store.canUndoLastSwipe

    /** 撤销上一张：卡片回卡堆顶部，收藏状态原样保留 */
    fun undoLastSwipe() {
        if (!model.store.canUndoLastSwipe) return
        mutate { model.store.undoLastSwipe() }
    }

    // ---------- 学习范围（学习地图）----------

    /**
     * 当前学习范围。空范围 = 全景刷所有卡。
     * 刻意**不落盘**：重启后卡堆"莫名变窄"很难排查，范围只在本次会话内有效。
     */
    val studyScope: com.knowflick.app.domain.StudyScope get() = model.store.studyScope

    /** 该范围下还剩多少张没学（地图与顶栏徽标共用） */
    val studyRemaining: Int get() = com.knowflick.app.domain.StudyMap.remaining(model.store.cards, model.store.studyScope)

    fun applyStudyScope(scope: com.knowflick.app.domain.StudyScope) {
        mutate {
            model.store.studyScope = scope
            model.store.recompute()
        }
    }

    fun clearStudyScope() {
        if (!model.store.studyScope.isActive) return
        applyStudyScope(com.knowflick.app.domain.StudyScope.None)
    }

    private val practiceStore = com.knowflick.app.data.SqlitePracticeStore(application, File(application.filesDir, "store"))
    var practiceSnapshot by mutableStateOf(com.knowflick.app.data.PracticeStore.Snapshot())
        private set
    var practiceNotice by mutableStateOf<String?>(null)
        private set
    private var practiceLoaded = false
    private var practiceLoadFailed = false

    /** 进入题库练习时读一次本机题库；损坏文件只报错，不用空表覆盖。 */
    fun loadPractice() {
        if (practiceLoaded) return
        practiceLoaded = true
        practiceStore.load().fold(
            onSuccess = {
                practiceSnapshot = it
                practiceLoadFailed = false
                practiceNotice = null
            },
            onFailure = {
                practiceLoadFailed = true
                practiceNotice = it.message ?: com.knowflick.app.data.PracticeStore.CORRUPT_MESSAGE
            },
        )
    }

    /** 把同步缓存里的题目导入本地题库（id 前缀 sync-，幂等），使其可在练习页/错题本中使用。 */
    fun importSyncedQuestionsToPractice() {
        loadPractice()
        if (practiceLoadFailed) return
        loadSyncExtras()
        val imported = syncExtras.filter { it.kind == com.knowflick.app.data.SyncExtrasStore.KIND_QUESTION }
        // 桌面推来的作答：题目标识按来源还原后并入本机作答记录（不可变事件，重复导入不追加）。
        val attemptItems = syncExtras.filter { it.kind == com.knowflick.app.data.SyncExtrasStore.KIND_ATTEMPT }
        for (item in attemptItems) {
            val attempt = com.knowflick.app.data.SyncExtrasStore.toPracticeAttempt(item) ?: continue
            val localQuestionId = com.knowflick.app.data.SyncEngine.localQuestionId(attempt.questionId, syncConfig.deviceId)
                ?: ("sync-" + attempt.questionId)
            if (practiceSnapshot.questions.none { it.id == localQuestionId }) continue
            practiceStore.importAttempt(attempt.copy(questionId = localQuestionId)).fold(
                onSuccess = { practiceSnapshot = it },
                onFailure = { error ->
                    practiceNotice = error.message ?: com.knowflick.app.data.PracticeStore.WRITE_MESSAGE
                },
            )
        }
        for (item in imported) {
            val question = com.knowflick.app.data.SyncExtrasStore.toPracticeQuestion(item) ?: continue
            // 本机推上去、又被桌面改过的题目：映射回本地 id 覆盖内容（作答记录保留），
            // 不另存一份只读副本；否则本地练习会一直用旧题干。
            val ownLocalId = com.knowflick.app.data.SyncEngine.localQuestionId(item.id, syncConfig.deviceId)
            if (ownLocalId != null) {
                if (practiceSnapshot.questions.any { it.id == ownLocalId }) {
                    practiceStore.updateQuestion(question.copy(id = ownLocalId)).fold(
                        onSuccess = { practiceSnapshot = it },
                        onFailure = { error ->
                            practiceNotice = error.message ?: com.knowflick.app.data.PracticeStore.WRITE_MESSAGE
                        },
                    )
                }
                continue
            }
            val remoteQuestion = question.copy(id = "sync-" + item.id)
            if (practiceSnapshot.questions.any { it.id == remoteQuestion.id }) continue
            practiceStore.importQuestion(remoteQuestion).fold(
                onSuccess = { practiceSnapshot = it },
                onFailure = { error ->
                    practiceNotice = error.message ?: com.knowflick.app.data.PracticeStore.WRITE_MESSAGE
                },
            )
        }
    }

    fun createJudgeQuestion(stem: String, correct: Boolean): Boolean {
        loadPractice()
        if (practiceLoadFailed) return false
        val result = practiceStore.addQuestion(
            snapshot = practiceSnapshot,
            type = com.knowflick.app.domain.QuestionType.JUDGE,
            stem = stem,
            answer = com.knowflick.app.domain.PracticeAnswer(bool = correct),
        )
        return result.fold(
            onSuccess = { (updated, _) ->
                practiceSnapshot = updated
                practiceNotice = null
                true
            },
            onFailure = { error ->
                practiceNotice = error.message ?: com.knowflick.app.data.PracticeStore.WRITE_MESSAGE
                false
            },
        )
    }

    fun submitPracticeAnswer(
        question: com.knowflick.app.domain.PracticeQuestion,
        raw: String,
        selfScore: Double?,
    ): com.knowflick.app.domain.GradeResult? {
        loadPractice()
        if (practiceLoadFailed) return null
        val result = practiceStore.recordAttempt(
            snapshot = practiceSnapshot,
            questionId = question.id,
            raw = raw,
            selfScore = selfScore,
            answeredAt = System.currentTimeMillis(),
        )
        return result.fold(
            onSuccess = { (updated, graded) ->
                practiceSnapshot = updated
                practiceNotice = null
                graded
            },
            onFailure = { error ->
                practiceNotice = error.message ?: com.knowflick.app.data.PracticeStore.WRITE_MESSAGE
                null
            },
        )
    }

    /** 仅触发重组（用于播放状态等非持久化状态变化） */
    fun bump() {
        version++
    }

    fun showNotice(message: String) {
        generateNotice = message
    }

    override fun onCleared() {
        syncServer?.stop()
        syncServer = null
        lanSyncJob?.cancel()
        lanSyncJob = null
        widgetSyncJob?.cancel()
        widgetSyncJob = null
        persistJob?.cancel()
        persistJob = null
        persistenceQueue.closeAfter(model.store.cards)
        speech.release()
        super.onCleared()
    }

    private fun schedulePersist() {
        if (persistJob?.isActive == true) return
        persistJob = viewModelScope.launch {
            delay(350)
            // 在主线程取不可变快照，串行 IO 保证旧快照不会覆盖新操作。
            val snapshot = model.store.cards.toList()
            persistenceQueue.enqueue(snapshot)
            com.knowflick.app.widget.WidgetCardRepository.notifyWidgetUpdate(getApplication())
        }
    }

    /** 生命周期 flush：同步把最新快照写盘，避免退到后台后被系统回收丢失最后一批改动。
     *  也作为 B8 同步完成点的强制落盘（400ms 有界等待，超时交给队列自然完成）。 */
    fun flushPending() {
        persistJob?.cancel()
        persistJob = null
        val snapshot = model.store.cards.toList()
        // 走串行队列的有界等待 flush：队列保证顺序，等待落盘完成再返回（不阻塞超过 400ms）。
        val accepted = persistenceQueue.flush(snapshot)
        if (!accepted) {
            // 队列已关闭（ViewModel 已清理）时直接同步写一次，避免静默丢数据。
            handlePersistenceResult(model.storage.saveCards(snapshot))
        }
    }

    private fun handlePersistenceResult(result: CardSaveResult) {
        viewModelScope.launch {
            persistenceNotice = when (result) {
                CardSaveResult.Saved -> null
                is CardSaveResult.SavedWithoutBackup -> "卡片已保存，但备份写入失败：${result.reason}"
                is CardSaveResult.Failed -> "卡片保存失败：${result.message}"
            }
        }
    }
}
