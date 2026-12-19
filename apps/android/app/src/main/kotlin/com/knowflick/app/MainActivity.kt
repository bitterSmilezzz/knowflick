package com.knowflick.app

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import com.knowflick.app.domain.NoteReachability
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.widget.Toast
import androidx.activity.enableEdgeToEdge
import androidx.core.content.ContextCompat
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.testTagsAsResourceId
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.lifecycle.lifecycleScope
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Alignment
import androidx.compose.ui.unit.dp
import com.knowflick.app.ui.AmbientAudioPlayerBar
import com.knowflick.app.ui.AudioConsoleSheet
import com.knowflick.app.ui.DeckScreen
import com.knowflick.app.ui.DetailScreen
import com.knowflick.app.ui.KnowFlickTheme
import com.knowflick.app.ui.StatsScreen
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** 应用入口：卡堆 / 详情 / 统计 / 知识库 / 设置；语音朗读挂接全局控制器 */
@OptIn(ExperimentalComposeUiApi::class)
class MainActivity : ComponentActivity() {

    private enum class Screen { DECK, DETAIL, STATS, SETTINGS, LIBRARY, QUIZ, GRAPH, MAP, PRACTICE, RECORDING, SYNC_EXTRAS }

    private val viewModel: KnowFlickViewModel by viewModels()

    private var screen by mutableStateOf(Screen.DECK)
    private var detailCardId by mutableStateOf<String?>(null)
    private var detailReturnScreen by mutableStateOf(Screen.DECK)

    /**
     * 笔记入口：直接打开列表。
     *
     * 以前这里会顺手拉起文件选择器——那时笔记只在内存里，不选文件列表就是空的。
     * P3-5.2 之后导入的笔记存在本机，打开列表应当先看到自己已有的笔记；
     * 导入入口留在列表屏的「选择 notes.json」按钮上，路径没变。
     */
    private fun openNoteList() {
        viewModel.openNoteList()
    }

    /** 笔记导入：读入文本后交给共享面板解析，不在这里写库。 */
    private val notesFilePicker = registerForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val loaded = runCatching {
                withContext(Dispatchers.IO) {
                    val name = uri.lastPathSegment ?: "note"
                    val text = contentResolver.openInputStream(uri)?.use { input ->
                        val out = java.io.ByteArrayOutputStream()
                        val buffer = ByteArray(8192)
                        var total = 0
                        val max = com.knowflick.app.data.NoteImport.MAX_BYTES
                        while (true) {
                            val read = input.read(buffer)
                            if (read < 0) break
                            total += read
                            if (total > max) error("导入文件过大，当前最多支持 ${max / 1024 / 1024} MB。")
                            out.write(buffer, 0, read)
                        }
                        out.toString(Charsets.UTF_8.name())
                    } ?: error("无法读取文件")
                    name to text
                }
            }
            loaded.fold(
                onSuccess = { (name, text) -> viewModel.acceptNotesFile(name, text) },
                onFailure = { error ->
                    android.widget.Toast.makeText(this@MainActivity, error.message ?: "读取文件失败", android.widget.Toast.LENGTH_SHORT).show()
                },
            )
        }
    }

    /**
     * 笔记只读列表的文件选择（P3-5.1）。
     *
     * 与上面的 notesFilePicker 分开：那个把内容交给卡片导入面板，
     * 这个保留原文给笔记列表。共用一个选择器会让用户分不清自己选了哪条路径。
     */
    private val noteFilePicker = registerForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val loaded = runCatching {
                withContext(Dispatchers.IO) {
                    val name = uri.lastPathSegment ?: "notes.json"
                    val text = contentResolver.openInputStream(uri)?.use { input ->
                        val out = java.io.ByteArrayOutputStream()
                        val buffer = ByteArray(8192)
                        var total = 0
                        val max = com.knowflick.app.data.NoteFileIO.MAX_IMPORT_BYTES
                        while (true) {
                            val read = input.read(buffer)
                            if (read < 0) break
                            total += read
                            if (total > max) error("笔记文件过大，当前最多支持 ${max / 1024 / 1024} MB。")
                            out.write(buffer, 0, read)
                        }
                        out.toString(Charsets.UTF_8.name())
                    } ?: error("无法读取文件")
                    name to text
                }
            }
            loaded.fold(
                onSuccess = { (name, text) -> viewModel.acceptNoteFile(name, text) },
                onFailure = { error ->
                    android.widget.Toast.makeText(this@MainActivity, error.message ?: "读取笔记失败", android.widget.Toast.LENGTH_SHORT).show()
                },
            )
        }
    }

    /**
     * 导出笔记给桌面：两个独立的选择器，因为系统一次只能建一个文件。
     *
     * 为什么用 CreateDocument 而不是自己拼路径：安卓的外部存储路径因机型而异，
     * 让系统带着用户选位置，比猜路径可靠，也不需要存储权限。
     */
    private val exportNotesPicker = registerForActivityResult(
        ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val bundle = viewModel.exportNotesForDesktop()
            if (bundle == null) return@launch
            writeTextToUri(uri, bundle.notesJson)
            noteExportPending = bundle
            exportRevisionsPicker.launch("note_revisions.json")
        }
    }

    private val exportRevisionsPicker = registerForActivityResult(
        ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        val bundle = noteExportPending ?: return@registerForActivityResult
        noteExportPending = null
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val ok = withContext(Dispatchers.IO) {
                runCatching {
                    contentResolver.openOutputStream(uri)?.use {
                        it.write(bundle.revisionsJson.toByteArray())
                    } ?: error("无法写入")
                }.isSuccess
            }
            if (ok) viewModel.onDesktopExportSucceeded()
            else viewModel.recordNoteExportFailure("写修订文件失败")
        }
    }

    /** 两份文件之间的中间状态：第一份写完后要接着写第二份。 */
    private var noteExportPending: com.knowflick.app.data.NoteExport.Bundle? = null

    private fun writeTextToUri(uri: android.net.Uri, text: String) {
        runCatching {
            contentResolver.openOutputStream(uri)?.use { it.write(text.toByteArray()) }
        }.onFailure { viewModel.recordNoteExportFailure("写文件失败：" + it.message) }
    }

    /** 知识库导入：选择 ZIP 备份包 / JSON 镜像文件并执行智能探测与预览 */
    private val importFilePicker = registerForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri != null) {
            viewModel.importFromUri(uri)
        }
    }

    /** Android 13+ 通知运行时权限：启动时一次性请求，拒绝也不纠缠（媒体通知会被系统隐藏） */
    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) {
        // 无论授权与否都照常运行：拒绝只是锁屏/通知栏看不到媒体播控，应用内播控不受影响
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        viewModel.noteReachability = NoteReachability {
            val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            val network = cm.activeNetwork ?: return@NoteReachability false
            val caps = cm.getNetworkCapabilities(network) ?: return@NoteReachability false
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        }
        screen = Screen.entries.firstOrNull { it.name == savedInstanceState?.getString("screen") } ?: Screen.DECK
        detailCardId = savedInstanceState?.getString("detailCardId")
        detailReturnScreen = Screen.entries.firstOrNull {
            it.name == savedInstanceState?.getString("detailReturnScreen")
        } ?: Screen.DECK
        handleIncomingIntent(intent)
        maybeRequestNotificationPermission()
        enableEdgeToEdge()
        setContent {
            // 共享界面里的「轻量提示」走宿主提供的实现：Android = 系统 Toast，
            // 与迁移前共享屏里直接 Toast 的用户可见行为完全一致（不提供则静默）。
            com.knowflick.app.ui.common.ProvideToastNotifier {
            // 导出面板的落地方式（写 Downloads / 系统分享）也由宿主提供
            com.knowflick.app.data.ProvideAndroidArchiveExporter {
            KnowFlickTheme(paperTheme = viewModel.currentPaperTheme) {
                val libraryState = rememberSaveableStateHolder()
                Box(
                    Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.background)
                        .safeDrawingPadding()
                        // 让 UIAutomator 能用稳定资源 ID 驱动 baseline profile 与性能回归。
                        .semantics { testTagsAsResourceId = true },
                ) {
                    when (screen) {
                        Screen.DECK -> {
                            // 显式读取 version 建立响应性，再把卡堆快照作为参数传给 DeckScreen：
                            // 卡堆是普通可变属性，Compose 观察不到它的变化，必须靠参数比较发现差异。
                            val deckVersion = viewModel.version
                            DeckScreen(
                                store = viewModel.model.store,
                                deck = if (viewModel.isReviewDeckMode) viewModel.reviewQueue else viewModel.model.store.deck,
                                version = deckVersion,
                                onMutate = viewModel::mutate,
                                showAIMark = viewModel.settings.showAIMark,
                                onOpenDetail = { card ->
                                    detailCardId = card.id
                                    detailReturnScreen = Screen.DECK
                                    screen = Screen.DETAIL
                                },
                                onOpenStats = { screen = Screen.STATS },
                                onOpenFavorites = { screen = Screen.LIBRARY },
                                onOpenSettings = { screen = Screen.SETTINGS },
                                onOpenGraph = { screen = Screen.GRAPH },
                                onOpenMap = { screen = Screen.MAP },
                                onOpenClip = { viewModel.openClipSheet() },
                                onOpenNotesImport = { viewModel.openNotesImport() },
                                onOpenNoteList = { openNoteList() },
                                onOpenHelp = { viewModel.openHelp() },
                                studyScopeLabel = viewModel.studyScope.describe(),
                                onOpenSync = { viewModel.openSyncSheet() },
                                isGenerating = viewModel.isGenerating,
                                notice = viewModel.persistenceNotice ?: viewModel.generateNotice,
                                onGenerateRequest = { viewModel.generateNewCards(count = 3) },
                                onOpenQuiz = {
                                    viewModel.startQuiz()
                                    screen = Screen.QUIZ
                                },
                                onOpenPractice = {
                                    viewModel.importSyncedQuestionsToPractice()
                                    screen = Screen.PRACTICE
                                },
                                onOpenRecording = { screen = Screen.RECORDING },
                                onOpenSyncedExtras = {
                                    viewModel.loadSyncExtras()
                                    screen = Screen.SYNC_EXTRAS
                                },
                                isAmbientMode = viewModel.speech.isAmbientMode,
                                onToggleAmbient = {
                                    viewModel.speech.toggleAmbient(viewModel.model.store.topCard)
                                    viewModel.bump()
                                },
                                canUndo = viewModel.canUndoLastSwipe,
                                onUndo = { viewModel.undoLastSwipe() },
                                onOpenBackupExport = { viewModel.openBackupExport() },
                                onPickImportFile = {
                                    importFilePicker.launch(arrayOf("application/zip", "application/x-zip-compressed", "application/json", "text/*", "*/*"))
                                },
                                onOpenSearch = { viewModel.openSearchSheet() },
                                isReviewMode = viewModel.isReviewDeckMode,
                                dueReviewCount = viewModel.dueCardsCount,
                                onToggleReviewMode = { viewModel.toggleReviewDeckMode() },
                                onSubmitReviewRating = { card, rating ->
                                    viewModel.submitReviewRating(card, rating)
                                },
                                reviewSessionCount = viewModel.reviewSessionCount,
                                // 桌面上没有的两项能力由宿主注入（迁进共享层时改成的槽位）：
                                // 微件是 Android 独有；海报导出要 Bitmap 光栅化。
                                onAddWidget = {
                                    val appWidgetManager = android.appwidget.AppWidgetManager.getInstance(this@MainActivity)
                                    if (appWidgetManager.isRequestPinAppWidgetSupported) {
                                        val component = android.content.ComponentName(
                                            this@MainActivity,
                                            com.knowflick.app.widget.DailyCardGlanceWidgetReceiver::class.java,
                                        )
                                        appWidgetManager.requestPinAppWidget(component, null, null)
                                    } else {
                                        Toast.makeText(
                                            this@MainActivity,
                                            "当前桌面启动器不支持直接锁定添加微件，请长按桌面手动添加",
                                            Toast.LENGTH_LONG,
                                        ).show()
                                    }
                                },
                                posterSheet = { card, onClose ->
                                    com.knowflick.app.ui.CardPosterExportSheet(card = card, onClose = onClose)
                                },
                            )
                        }
                        Screen.DETAIL -> {
                            val card = remember(detailCardId, viewModel.version) {
                                viewModel.model.store.cards.firstOrNull { it.id == detailCardId }
                            }
                            if (card == null) {
                                screen = detailReturnScreen
                            } else {
                                val isFavorite = card.isFavorite
                                // 相关卡片推荐：算法在共享的 :domain `RelatedCards`（桌面详情页用同一份，
                                // 不再把打分逻辑抄在宿主里）
                                val relatedCards = remember(card.id, viewModel.version) {
                                    com.knowflick.app.domain.RelatedCards.pick(card, viewModel.model.store.cards)
                                }
                                DetailScreen(
                                    card = card,
                                    isFavorite = isFavorite,
                                    showAIMark = viewModel.settings.showAIMark,
                                    isSpeakingState = viewModel.speech.speakingCardId == card.id && viewModel.speech.isSpeaking,
                                    onToggleFavorite = {
                                        viewModel.mutate { viewModel.model.store.toggleFavorite(card) }
                                    },
                                    onToggleSpeech = {
                                        viewModel.speech.toggle(card)
                                        viewModel.bump()
                                    },
                                    onBack = {
                                        viewModel.closeChat()
                                        screen = detailReturnScreen
                                    },
                                    chatSession = viewModel.currentChatSession,
                                    isChatStreaming = viewModel.isChatStreaming,
                                    chatErrorMessage = viewModel.chatErrorMessage,
                                    savedChatMessageIds = viewModel.savedChatMessageIds,
                                    onOpenChat = { viewModel.openChat(card) },
                                    onCloseChat = { viewModel.closeChat() },
                                    onSendChatMessage = { prompt -> viewModel.sendChatMessage(prompt) },
                                    onCancelChatStreaming = { viewModel.cancelChatStreaming() },
                                    onClearChatSession = { viewModel.clearCurrentChatSession() },
                                    onSpeakChatMessage = { text -> viewModel.speech.speakText(text) },
                                    onDeriveCardFromChat = { messageId, content ->
                                        viewModel.deriveAndSaveCardFromChat(messageId, content, card)
                                        Toast.makeText(this@MainActivity, "已将洞见沉淀为新卡片并置顶插入卡堆", Toast.LENGTH_SHORT).show()
                                    },
                                    onExportChatMarkdown = {
                                        val markdown = viewModel.exportCurrentChatMarkdown()
                                        if (!markdown.isNullOrBlank()) {
                                            val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                                            val clip = ClipData.newPlainText("KnowFlick 追问笔记", markdown)
                                            clipboard.setPrimaryClip(clip)
                                            Toast.makeText(this@MainActivity, "已复制追问 Markdown 笔记到剪贴板", Toast.LENGTH_SHORT).show()
                                        } else {
                                            Toast.makeText(this@MainActivity, "当前无追问内容可导出", Toast.LENGTH_SHORT).show()
                                        }
                                    },
                                    relatedCards = relatedCards,
                                    onSelectRelatedCard = { related ->
                                        viewModel.closeChat()
                                        detailCardId = related.id
                                    },
                                    // 两个 Sheet 由宿主提供（共享屏只负责「什么时候显示」）
                                    chatSheet = { onClose ->
                                        com.knowflick.app.ui.CardFollowUpChatSheet(
                                            card = card,
                                            session = viewModel.currentChatSession,
                                            isStreaming = viewModel.isChatStreaming,
                                            errorMessage = viewModel.chatErrorMessage,
                                            savedMessageIds = viewModel.savedChatMessageIds,
                                            onSendMessage = { prompt -> viewModel.sendChatMessage(prompt) },
                                            onCancelStreaming = { viewModel.cancelChatStreaming() },
                                            onClearSession = { viewModel.clearCurrentChatSession() },
                                            onSpeakMessage = { text -> viewModel.speech.speakText(text) },
                                            onDeriveCard = { messageId, content ->
                                                viewModel.deriveAndSaveCardFromChat(messageId, content, card)
                                                Toast.makeText(this@MainActivity, "已将洞见沉淀为新卡片并置顶插入卡堆", Toast.LENGTH_SHORT).show()
                                            },
                                            onExportMarkdown = {
                                                val markdown = viewModel.exportCurrentChatMarkdown()
                                                if (!markdown.isNullOrBlank()) {
                                                    val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                                                    val clip = ClipData.newPlainText("KnowFlick 追问笔记", markdown)
                                                    clipboard.setPrimaryClip(clip)
                                                    Toast.makeText(this@MainActivity, "已复制追问 Markdown 笔记到剪贴板", Toast.LENGTH_SHORT).show()
                                                } else {
                                                    Toast.makeText(this@MainActivity, "当前无追问内容可导出", Toast.LENGTH_SHORT).show()
                                                }
                                            },
                                            onClose = onClose,
                                        )
                                    },
                                    posterSheet = { onClose ->
                                        com.knowflick.app.ui.CardPosterExportSheet(card = card, onClose = onClose)
                                    },
                                )
                            }
                        }
                        Screen.STATS -> {
                            StatsScreen(
                            cards = viewModel.model.store.cards,
                            onBack = { screen = Screen.DECK },
                            onStartDueReview = {
                                viewModel.startDueReview()
                                screen = Screen.QUIZ
                            },
                            onOpenCardDetail = { cardId ->
                                detailCardId = cardId
                                detailReturnScreen = Screen.STATS
                                screen = Screen.DETAIL
                            },
                            )
                        }
                        Screen.SETTINGS -> {
                            com.knowflick.app.ui.SettingsScreen(
                            initial = viewModel.settings,
                            initialApiKey = viewModel.currentApiKey(),
                            initialSpeech = viewModel.speechSettings,
                            initialSpeechKey = viewModel.currentSpeechApiKey(),
                            onBack = { screen = Screen.DECK },
                            onTestConnection = { temp, key -> viewModel.testConnection(temp, key) },
                            onSave = { updated, key -> viewModel.saveSettings(updated, key) },
                            onSaveSpeech = { speech, key -> viewModel.saveSpeechSettings(speech, key) },
                            isSavingSettings = viewModel.isSavingSettings,
                            isSavingAiSettings = viewModel.isSavingAiSettings,
                            isSavingSpeechSettings = viewModel.isSavingSpeechSettings,
                            aiSaveNotice = viewModel.aiSaveNotice,
                            aiSaveSucceeded = viewModel.aiSaveSucceeded,
                            speechSaveNotice = viewModel.speechSaveNotice,
                            speechSaveSucceeded = viewModel.speechSaveSucceeded,
                            onClearAiSaveNotice = viewModel::clearAiSaveNotice,
                            onClearSpeechSaveNotice = viewModel::clearSpeechSaveNotice,
                            credentialsEncrypted = viewModel.credentialsEncrypted,
                            currentPaperTheme = viewModel.currentPaperTheme,
                            onSelectPaperTheme = viewModel::setPaperTheme,
                            soundEffectsEnabled = viewModel.settings.soundEffectsEnabled,
                            onToggleSoundEffects = viewModel::setSoundEffectsEnabled,
                            )
                        }
                        Screen.QUIZ -> {
                            val session = viewModel.quizSession
                            if (session == null) {
                                screen = Screen.DECK
                            } else {
                                com.knowflick.app.ui.QuizScreen(
                                    session = session,
                                    onRate = { rating -> viewModel.rateQuiz(rating) },
                                    onNextRound = { viewModel.nextQuizRound() },
                                    onRetestWeakCards = { ratings -> viewModel.retestWeakCards(ratings) },
                                    onOpenChat = { card ->
                                        detailCardId = card.id
                                        detailReturnScreen = Screen.QUIZ
                                        screen = Screen.DETAIL
                                        viewModel.openChat(card)
                                    },
                                    onPromoteCardToDeck = { card ->
                                        viewModel.promoteCardToDeck(card)
                                        android.widget.Toast.makeText(this@MainActivity, "已置顶「${card.headline}」到卡堆", android.widget.Toast.LENGTH_SHORT).show()
                                    },
                                    onExit = {
                                        viewModel.exitQuiz()
                                        screen = Screen.DECK
                                    },
                                )
                            }
                        }
                        Screen.SYNC_EXTRAS -> {
                            com.knowflick.app.ui.SyncedExtrasScreen(
                                items = viewModel.syncExtras,
                                error = viewModel.syncExtrasError,
                                onRefresh = { viewModel.loadSyncExtras() },
                                onExit = { screen = Screen.DECK },
                                onSaveAsNote = { item -> viewModel.saveSyncedExtraAsNote(item) },
                            )
                        }
                        Screen.RECORDING -> {
                            com.knowflick.app.ui.RecordingScreen(
                                onExit = { screen = Screen.DECK },
                                onTranscribe = { name, bytes -> viewModel.transcribeRecording(name, bytes) },
                            )
                        }
                        Screen.PRACTICE -> {
                            val snapshot = viewModel.practiceSnapshot
                            com.knowflick.app.ui.PracticeScreen(
                                questions = snapshot.questions,
                                wrongIds = snapshot.wrongIds,
                                answeredCount = snapshot.attempts.size,
                                onAnswer = { question, raw, selfScore ->
                                    viewModel.submitPracticeAnswer(question, raw, selfScore)
                                },
                                onCreateJudge = { stem, correct ->
                                    viewModel.createJudgeQuestion(stem, correct)
                                },
                                onExit = { screen = Screen.DECK },
                                statusMessage = viewModel.practiceNotice,
                            )
                        }
                        Screen.LIBRARY -> libraryState.SaveableStateProvider("library") {
                            com.knowflick.app.ui.LibraryScreen(
                                cards = viewModel.model.store.cards,
                                version = viewModel.version,
                                onOpenDetail = { card ->
                                    detailCardId = card.id
                                    detailReturnScreen = Screen.LIBRARY
                                    screen = Screen.DETAIL
                                },
                                onBack = { screen = Screen.DECK },
                                onShareFavorites = { favorites ->
                                    shareFile("KnowFlick 收藏笔记.md") {
                                        com.knowflick.app.data.CardExportEngine.exportMarkdownSingleFile(
                                            favorites,
                                            "KnowFlick 知识收藏阁",
                                        )
                                    }
                                },
                                onShareArchive = { cards ->
                                    shareFile("knowflick_cards.json") {
                                        com.knowflick.app.data.CardExportEngine.exportJSONArchive(cards)
                                    }
                                },
                                onPickImportFile = {
                                    importFilePicker.launch(arrayOf("application/zip", "application/x-zip-compressed", "application/json", "text/*", "*/*"))
                                },
                                onOpenBackupExport = { viewModel.openBackupExport() },
                                onOpenSearch = { viewModel.openSearchSheet() },
                                onOpenGraph = { screen = Screen.GRAPH },
                            )
                        }
                        Screen.MAP -> key(viewModel.version) {
                            com.knowflick.app.ui.map.LearningMapScreen(
                                cards = viewModel.model.store.cards,
                                scope = viewModel.studyScope,
                                onBack = { screen = Screen.DECK },
                                onApplyScope = { scope -> viewModel.applyStudyScope(scope) },
                            )
                        }

                        Screen.GRAPH -> com.knowflick.app.ui.graph.KnowledgeGraphScreen(
                            cards = viewModel.model.store.cards,
                            onBack = { screen = Screen.DECK },
                            onSelectCard = { card ->
                                detailCardId = card.id
                                detailReturnScreen = Screen.GRAPH
                                screen = Screen.DETAIL
                            },
                            onPromoteToTop = { card ->
                                viewModel.promoteCardToDeck(card)
                                screen = Screen.DECK
                            },
                        )
                    }

                    // 悬浮 Mini Player 播控条（当有播放任务且控制台与全屏面板未展开时常显）
                    if (!viewModel.showAudioConsole && !viewModel.showBackupExportSheet &&
                        !viewModel.showSearchSheet && !viewModel.showSyncSheet && !viewModel.showClipSheet
                    ) {
                        AmbientAudioPlayerBar(
                            controller = viewModel.speech,
                            onOpenConsole = { viewModel.openAudioConsole() },
                            modifier = Modifier
                                .align(Alignment.BottomCenter)
                                .padding(bottom = if (screen == Screen.DECK) 96.dp else 20.dp),
                        )
                    }

                    // 语音听书全功能控制台沉浸面板
                    if (viewModel.showAudioConsole) {
                        AudioConsoleSheet(
                            controller = viewModel.speech,
                            onClose = { viewModel.closeAudioConsole() },
                        )
                    }

                    // 离线归档与全量备份导出浮层面板
                    if (viewModel.showBackupExportSheet) {
                        com.knowflick.app.ui.BackupExportSheet(
                            allCards = viewModel.model.store.cards,
                            favoriteCards = viewModel.model.store.favorites,
                            historyCards = viewModel.model.store.history,
                            settingsJson = viewModel.settings.toJson(),
                            onClose = { viewModel.closeBackupExport() },
                        )
                    }

                    // 全局全文检索与多维筛选浮层面板
                    if (viewModel.showSearchSheet) {
                        val searchResults = remember(
                            viewModel.searchQuery,
                            viewModel.searchCategory,
                            viewModel.searchSource,
                            viewModel.searchIntent,
                            viewModel.model.store.cards,
                            viewModel.version,
                        ) {
                            viewModel.getSearchResults()
                        }
                        com.knowflick.app.ui.SearchSheet(
                            query = viewModel.searchQuery,
                            onQueryChange = { viewModel.updateSearchQuery(it) },
                            selectedCategory = viewModel.searchCategory,
                            onCategoryChange = { viewModel.updateSearchCategory(it) },
                            selectedSource = viewModel.searchSource,
                            onSourceChange = { viewModel.updateSearchSource(it) },
                            allCards = viewModel.model.store.cards,
                            searchResults = searchResults,
                            searchHistory = viewModel.searchHistory,
                            onAddSearchHistory = { viewModel.addSearchHistory(it) },
                            onRemoveSearchHistory = { viewModel.removeSearchHistory(it) },
                            onClearSearchHistory = { viewModel.clearSearchHistory() },
                            onOpenDetail = { card ->
                                detailCardId = card.id
                                detailReturnScreen = screen
                                screen = Screen.DETAIL
                                viewModel.closeSearchSheet()
                            },
                            onOpenChat = { card ->
                                detailCardId = card.id
                                detailReturnScreen = screen
                                screen = Screen.DETAIL
                                viewModel.openChat(card)
                                viewModel.closeSearchSheet()
                            },
                            onPromoteToDeck = { card ->
                                viewModel.promoteCardToDeck(card)
                                screen = Screen.DECK
                                viewModel.closeSearchSheet()
                            },
                            onToggleFavorite = { card ->
                                viewModel.mutate { viewModel.model.store.toggleFavorite(card) }
                            },
                            onResetFilters = { viewModel.clearSearchFilters() },
                            onClose = { viewModel.closeSearchSheet() },
                        )
                    }

                    // 网页剪藏面板（分享链接与手动粘贴同一条路径）
                    if (viewModel.showNotesImport) {
                        com.knowflick.app.ui.NotesImportSheet(
                            aiConfigured = viewModel.settings.isConfigured,
                            existingCards = viewModel.model.store.cards,
                            incomingFileName = viewModel.notesFileName,
                            incomingFileText = viewModel.notesFileText,
                            onParseRules = { text, fileName -> com.knowflick.app.data.NoteImport.parse(text, fileName) },
                            onTransform = { note -> viewModel.transformClipNote(note) },
                            onImport = { cards, insertAtTop -> viewModel.importClippedCards(cards, insertAtTop) },
                            onPickFile = {
                                notesFilePicker.launch(arrayOf("text/*", "application/json", "*/*"))
                            },
                            onClose = viewModel::closeNotesImport,
                        )
                    }
                    // 笔记工作区（P3-5.1 读 / P3-5.2 编辑 / P3-5.4 宽屏双栏）。
                    // 放在这里而不是塞进卡片链路：它是另一条路径，读的是原文而非拆成卡片。
                    // 单栏与双栏的取舍在 NoteWorkspaceScreen 里按可用宽度决定，
                    // 宿主只提供数据与导航回调——排法变化不改变编辑保存路径。
                    val openedNote = viewModel.openNote
                    if (viewModel.showNoteList) {
                        val pendingDesktopSyncTick = viewModel.pendingDesktopSyncCount
                        com.knowflick.app.ui.NoteWorkspaceScreen(
                            notes = viewModel.noteList,
                            openedNote = openedNote,
                            skippedOnImport = viewModel.noteListSkipped,
                            pendingDesktopHint = if (pendingDesktopSyncTick >= 0) viewModel.pendingDesktopSyncHint() else null,
                            importNotice = viewModel.noteImportNotice,
                            onOpenNote = viewModel::openNoteDetail,
                            onBackToList = viewModel::backToNoteList,
                            onClose = viewModel::closeNoteList,
                            onPickFile = {
                                noteFilePicker.launch(arrayOf("application/json", "text/*", "*/*"))
                            },
                            onSave = viewModel::saveNote,
                            // 删除是 suspend 且带回原因：直接交方法引用，界面自己 await。
                            onDeleteNote = viewModel::deleteOpenNote,
                            // 恢复在列表里触发（回收站里的笔记未必打得开详情），
                            // 所以这里包一层协程，失败原因回到列表提示位。
                            onRestoreNote = { note ->
                                lifecycleScope.launch {
                                    viewModel.restoreNote(note.id)?.let { viewModel.recordNoteNotice(it) }
                                }
                            },                            conflictPanel = {
                                com.knowflick.app.ui.sync.NoteConflictPanel(
                                    conflicts = viewModel.syncConflicts,
                                    error = viewModel.syncConflictsError,
                                    busy = viewModel.syncBusy,
                                    // 面板要求同步返回，所以这里用 runBlocking 之外的写法：
                                    // Compose 的 onClick 不是 suspend，交给协程并用局部状态回填结果。
                                    // 面板自己 await 结果：这里直接给出 suspend 实现，
                                    // 失败原因由面板显示，不再由宿主另记一条（会重复）。
                                    onResolve = { conflict, resolution, mergedBody ->
                                        viewModel.resolveSyncConflict(conflict, resolution, null, mergedBody)
                                    },
                                )
                            },
                            onExportForDesktop = { exportNotesPicker.launch("notes.json") },
                            syncPanel = {
                                com.knowflick.app.ui.NoteSyncPanel(
                                    baseUrl = viewModel.syncConfig.baseUrl,
                                    username = viewModel.syncConfig.username,
                                    notice = viewModel.syncNotice,
                                    busy = viewModel.syncBusy,
                                    encryptionEnabled = viewModel.syncEncryptionEnabled,
                                    onSaveConfig = { url, user, password, passphrase ->
                                        lifecycleScope.launch {
                                            viewModel.saveSyncConfig(url, user, password, passphrase)?.let {
                                                viewModel.recordSyncFailure(it)
                                            }
                                        }
                                        null
                                    },
                                    onDisableEncryption = {
                                        lifecycleScope.launch {
                                            viewModel.clearSyncEncryption()?.let {
                                                viewModel.recordSyncFailure(it)
                                            }
                                        }
                                    },
                                    onSync = {
                                        lifecycleScope.launch {
                                            viewModel.runNoteSync()?.let { viewModel.recordSyncFailure(it) }
                                        }
                                        null
                                    },
                                    // 回退点：同步是唯一会改坏已有数据的功能，
                                    // 这里给用户一条回到同步前的路。
                                    snapshots = viewModel.syncSnapshots,
                                    onRestoreSnapshot = { name ->
                                        lifecycleScope.launch {
                                            viewModel.restoreSyncSnapshot(name)?.let {
                                                viewModel.recordNoteNotice(it)
                                            }
                                        }
                                        null
                                    },
                                )
                            },
                        )
                    }
                    if (viewModel.showHelp) {
                        com.knowflick.app.ui.HelpSheet(onClose = viewModel::closeHelp)
                    }
                    if (viewModel.showClipSheet) {
                        com.knowflick.app.ui.ClipSheet(
                            initialText = viewModel.clipSeed,
                            aiConfigured = viewModel.settings.isConfigured,
                            onFetch = { text -> com.knowflick.app.data.WebClipFetcher.clip(text) },
                            onTransform = { note -> viewModel.transformClipNote(note) },
                            onImport = { cards, insertAtTop -> viewModel.importClippedCards(cards, insertAtTop) },
                            onClose = viewModel::closeClipSheet,
                        )
                    }

                    if (viewModel.showSyncSheet) {
                        com.knowflick.app.ui.sync.SyncSheet(
                            isServerRunning = viewModel.isSyncServerRunning,
                            serverPort = viewModel.syncServerPort,
                            localIp = viewModel.syncLocalIp,
                            accessCode = viewModel.syncAccessCode,
                            onToggleServer = viewModel::setSyncServerEnabled,
                            onExecuteSync = viewModel::executeLanSync,
                            versionHint = viewModel::syncVersionHint,
                            onClose = { viewModel.closeSyncSheet() },
                        )
                    }

                    // 归档导入预览与策略确认弹窗
                    viewModel.importPreview?.let { preview ->
                        com.knowflick.app.ui.ImportRestoreDialog(
                            preview = preview,
                            onConfirm = { strategy ->
                                viewModel.applyArchiveRestore(preview, strategy)
                            },
                            onDismiss = {
                                viewModel.dismissImportPreview()
                            },
                        )
                    }
                }
            }
            }
            } // ProvideAndroidArchiveExporter
        }
    }

    /** 一次性请求 POST_NOTIFICATIONS：仅 API 33+ 且未授权时发起，不重复纠缠 */
    private fun maybeRequestNotificationPermission() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        val granted = ContextCompat.checkSelfPermission(
            this,
            android.Manifest.permission.POST_NOTIFICATIONS,
        ) == PackageManager.PERMISSION_GRANTED
        if (!granted) {
            notificationPermissionLauncher.launch(android.Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    /** 文本生成与文件写入都在 IO 线程执行，大卡库导出不会阻塞知识库界面。 */
    private fun shareFile(title: String, createText: () -> String) {
        lifecycleScope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    val text = createText()
                    com.knowflick.app.data.ShareFileWriter.create(this@MainActivity, text, title)
                }
            }.onSuccess { shared ->
                val intent = Intent(Intent.ACTION_SEND).apply {
                    type = shared.mimeType
                    putExtra(Intent.EXTRA_STREAM, shared.uri)
                    putExtra(Intent.EXTRA_TITLE, title)
                    clipData = ClipData.newRawUri(title, shared.uri)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
                startActivity(Intent.createChooser(intent, title))
            }.onFailure { error ->
                viewModel.showNotice("导出失败：${error.message ?: "无法创建分享文件"}")
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    private fun handleIncomingIntent(intent: Intent?) {
        val targetCardId = intent?.getStringExtra("EXTRA_CARD_ID")
        if (!targetCardId.isNullOrBlank()) {
            detailCardId = targetCardId
            detailReturnScreen = Screen.DECK
            screen = Screen.DETAIL
        }
        // 浏览器「分享 → KnowFlick」：直接进剪藏面板并自动开始抽取，用户不用再点一次
        if (intent?.action == Intent.ACTION_SEND && intent.type == "text/plain") {
            val shared = intent.getStringExtra(Intent.EXTRA_TEXT)?.trim().orEmpty()
            if (shared.isNotEmpty()) {
                intent.removeExtra(Intent.EXTRA_TEXT)  // 配置变更/重新 resume 时不再重复弹
                viewModel.openClipSheet(sharedText = shared)
            }
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putString("screen", screen.name)
        outState.putString("detailCardId", detailCardId)
        outState.putString("detailReturnScreen", detailReturnScreen.name)
        super.onSaveInstanceState(outState)
    }

    override fun onPause() {
        super.onPause()
        viewModel.flushPending()
    }
}
