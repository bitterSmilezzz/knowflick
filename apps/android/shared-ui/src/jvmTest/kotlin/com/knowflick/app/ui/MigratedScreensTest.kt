package com.knowflick.app.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.runComposeUiTest
import androidx.compose.ui.unit.dp
import com.knowflick.app.domain.WebClipDigest
import com.knowflick.app.data.CategoryStampColor
import com.knowflick.app.domain.ArchiveExportFormat
import com.knowflick.app.domain.ArchiveExportScope
import com.knowflick.app.domain.CardSource
import com.knowflick.app.domain.KnowledgeCard
import com.knowflick.app.domain.NoteSaveOutcome
import com.knowflick.app.domain.NoteView
import com.knowflick.app.ui.common.ArchiveExporter
import com.knowflick.app.ui.common.LocalArchiveExporter
import com.knowflick.app.ui.common.MarkdownText
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

/**
 * 迁移进共享模块的真实界面，在**非 Android 的 JVM 宿主**上离屏渲染。
 *
 * 这些用例的价值不在断言本身，而在于：它们能在没有 Android 运行时的机器上跑绿——
 * 这正是「一份界面代码跑四端」的可验证形式。加新界面进 :shared-ui 时，
 * 都在这里补一条渲染用例。
 */
class MigratedScreensTest {

    private fun favoriteCard(headline: String) = KnowledgeCard(
        id = "SHARED-$headline",
        category = "计算机与 AI",
        headline = headline,
        summary = "共享界面在桌面 JVM 上渲染",
        details = "正文",
        links = emptyList(),
        source = CardSource.AI,
        createdAt = 1_700_000_000_000L,
        isFavorite = true,
        favoritedAt = 1_700_000_500_000L,
    )

    /** 分类印章色是随界面一起迁进来的（原来在 app 的 data 包），四领域色温仍要对得上。 */
    @Test
    fun categoryStampColorStillCoversFourDomains() {
        val cs = CategoryStampColor.forCategory("计算机与 AI")
        val biz = CategoryStampColor.forCategory("中级会计")
        val sci = CategoryStampColor.forCategory("天体物理")
        val other = CategoryStampColor.forCategory("未分类的内容")
        assertNotEquals(cs, biz)
        assertNotEquals(cs, sci)
        assertNotEquals(sci, other)
    }

    /** LibraryScreen（323 行，原 app 模块）在桌面渲染：标签计数与卡片标题都来自真实数据。 */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun libraryScreenRendersOnDesktop() = runComposeUiTest {
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                LibraryScreen(
                    cards = listOf(favoriteCard("跨端共享的收藏卡")),
                    version = 7,
                    onOpenDetail = {},
                    onBack = {},
                    onShareFavorites = {},
                    onShareArchive = {},
                    onPickImportFile = {},
                )
            }
        }
        onNodeWithText("收藏 1").assertExists()
        onNodeWithText("历史 0").assertExists()
    }

    /** MarkdownTextRenderer（298 行）在桌面渲染出行内样式文本。 */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun markdownRendererRendersOnDesktop() = runComposeUiTest {
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                MarkdownText(markdown = "**加粗**与正文")
            }
        }
        // 渲染成文本节点即可——重点是这条路径在桌面 JVM 上不炸
        onNodeWithText("加粗", substring = true).assertExists()
    }

    /** 桌面没有系统分享：保存按钮用宿主文案，分享入口不出现。 */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun backupExportSheetHidesShareWhenHostCannotShare() = runComposeUiTest {
        val exporter = object : ArchiveExporter {
            override val canShare: Boolean = false
            override val saveLabel: String = "另存为"
            override suspend fun export(
                scope: ArchiveExportScope,
                format: ArchiveExportFormat,
                cards: List<KnowledgeCard>,
                settingsJson: String?,
            ): Result<String> = Result.success("unused")
        }
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                CompositionLocalProvider(LocalArchiveExporter provides exporter) {
                    BackupExportSheet(
                        allCards = listOf(favoriteCard("导出用卡")),
                        favoriteCards = emptyList(),
                        historyCards = emptyList(),
                        onClose = {},
                    )
                }
            }
        }
        onNodeWithText("另存为").assertExists()
        onAllNodesWithText("系统分享").assertCountEquals(0)
        onNodeWithText("数据归档与全量备份").assertExists()
    }

    /** Android 有系统分享：两个动作都在。 */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun backupExportSheetShowsShareWhenHostCanShare() = runComposeUiTest {
        val exporter = object : ArchiveExporter {
            override val canShare: Boolean = true
            override val saveLabel: String = "保存至下载目录"
            override suspend fun export(
                scope: ArchiveExportScope,
                format: ArchiveExportFormat,
                cards: List<KnowledgeCard>,
                settingsJson: String?,
            ): Result<String> = Result.success("unused")
        }
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                CompositionLocalProvider(LocalArchiveExporter provides exporter) {
                    BackupExportSheet(
                        allCards = listOf(favoriteCard("导出用卡")),
                        favoriteCards = emptyList(),
                        historyCards = emptyList(),
                        onClose = {},
                    )
                }
            }
        }
        onNodeWithText("保存至下载目录").assertExists()
        onNodeWithText("系统分享").assertExists()
    }

    /**
     * 剪藏按 mac 三步走：预览正文之后还要挑卡片、再确认，才写库。
     * 抓取和提炼都是假的，用来钉住「提炼」本身不会入库。
     */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun clipSheetImportsOnlyAfterCardSelection() = runComposeUiTest {
        val card = favoriteCard("从网页提炼的卡")
        var imported: List<KnowledgeCard>? = null
        var pinned: Boolean? = null
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                ClipSheet(
                    aiConfigured = true,
                    onFetch = {
                        WebClipDigest(
                            sourceURL = "https://example.com/post",
                            pageURL = "https://example.com/post",
                            title = "示例页",
                            siteName = "Example",
                            description = "",
                            text = "示例正文",
                            truncated = false,
                        )
                    },
                    onTransform = { listOf(card) },
                    onImport = { cards, insertAtTop ->
                        imported = cards
                        pinned = insertAtTop
                        "导入完成：新增 ${cards.size} 张，跳过重复卡 0 张。"
                    },
                    onClose = {},
                )
            }
        }
        onNodeWithText("网页链接").performTextInput("https://example.com/post")
        onNodeWithText("抓取并预览正文").performClick()
        onNodeWithText("示例正文").assertExists()
        onAllNodesWithText("确认导入（1 张）").assertCountEquals(0)
        onNodeWithText("AI 提炼成卡片").performClick()
        onNodeWithText("从网页提炼的卡").assertExists()
        onNodeWithText("确认导入（1 张）").performClick()
        onNodeWithText("导入完成：新增 1 张，跳过重复卡 0 张。").assertExists()
        assertEquals(listOf(card.id), imported?.map { it.id })
        assertEquals(true, pinned)
    }

    @OptIn(ExperimentalTestApi::class)
    @Test
    fun notesImportAndHelpSheetsRender() = runComposeUiTest {
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                NotesImportSheet(
                    aiConfigured = false,
                    existingCards = emptyList(),
                    onParseRules = { _, _ -> emptyList() },
                    onTransform = { emptyList() },
                    onImport = { _, _ -> "ok" },
                    onPickFile = {},
                    onClose = {},
                )
            }
        }
        onNodeWithText("导入笔记").assertExists()
        onNodeWithText("解析笔记").assertExists()
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                HelpSheet(onClose = {})
            }
        }
        onNodeWithText("快捷键").assertExists()
        onNodeWithText("导入笔记为卡片…").assertExists()
    }

    /**
     * 笔记详情（P3-5.2）：有宿主保存入口时才出现「编辑」，点开是标题 + 正文两个输入框。
     *
     * 只读态与可编辑态必须**看得出来**：旧版这一屏永远显示「只读」，
     * 用户会以为手机上没法改自己写的东西。
     */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun noteDetailShowsEditOnlyWhenHostCanSave() = runComposeUiTest {
        val note = NoteView(id = "n1", title = "桌面标题", bodyMd = "正文第一段", currentRevision = 3)
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                NoteDetailScreen(
                    note = note,
                    allNotes = listOf(note),
                    onOpenNote = {},
                    onClose = {},
                )
            }
        }
        onAllNodesWithText("编辑").assertCountEquals(0)
        onNodeWithText("修订 3 · 只读").assertExists()

        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                NoteDetailScreen(
                    note = note,
                    allNotes = listOf(note),
                    onOpenNote = {},
                    onClose = {},
                    onSave = { _, _, _ -> NoteSaveOutcome.Unchanged },
                )
            }
        }
        onNodeWithText("编辑").assertExists()
        onNodeWithText("编辑").performClick()
        // 进入编辑：标题与正文换成输入框，保存/取消可见，正文的只读渲染让位。
        onNodeWithText("标题").assertExists()
        onNodeWithText("正文（Markdown）").assertExists()
        onNodeWithText("保存").assertExists()
        onNodeWithText("取消").assertExists()
    }

    /**
     * 笔记工作区（P3-5.4）：宽窗口并排显示列表与正文。
     *
     * 证据是「同一篇笔记的标题同时出现两次」——左栏列表行一次、右栏详情标题一次，
     * 再叠加正文与左栏独有的「选择 notes.json」。只断言正文存在无法区分
     * 「双栏」与「单栏详情」：那两种排法都会显示正文。
     */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun noteWorkspaceShowsListAndBodyTogetherOnWideWindow() = runComposeUiTest {
        // 正文首行会被列表行当预览显示，所以断言用**第二段**：它只会出现在正文窗格，
        // 用它才能区分「双栏」与「单栏详情」。
        val note = NoteView(
            id = "n1",
            title = "桌面标题",
            bodyMd = "开头摘要\n\n正文深处的段落",
            currentRevision = 3,
        )
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                // requiredSize 忽略测试窗口的实际尺寸：分档只看这个盒子的可用宽度。
                Box(Modifier.requiredSize(900.dp, 600.dp)) {
                    NoteWorkspaceScreen(
                        notes = listOf(note),
                        openedNote = note,
                        onOpenNote = {},
                        onBackToList = {},
                        onClose = {},
                        onPickFile = {},
                        onSave = { _, _, _ -> NoteSaveOutcome.Unchanged },
                    )
                }
            }
        }
        onAllNodesWithText("桌面标题").assertCountEquals(2)
        onNodeWithText("选择 notes.json").assertExists()
        onAllNodesWithText("正文深处的段落", substring = true).assertCountEquals(1)
        onNodeWithText("修订 3 · 本机可编辑").assertExists()
        // 右侧有内容时不该出现空态文案。
        onAllNodesWithText("没有打开的笔记").assertCountEquals(0)
    }

    /**
     * 宽窗口但还没选笔记：右栏是空态而不是一片空白，左栏仍可点开。
     * 点列表行走的是与单栏相同的 onOpenNote 回调。
     */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun noteWorkspaceWideWindowWithoutSelectionShowsEmptyReaderAndOpensFromList() =
        runComposeUiTest {
            var opened: String? = null
            val first = NoteView(id = "n1", title = "第一篇", bodyMd = "第一篇摘要", currentRevision = 1)
            val second = NoteView(
                id = "n2",
                title = "第二篇",
                bodyMd = "第二篇摘要\n\n第二篇深处",
                currentRevision = 2,
            )
            setContent {
                KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                    Box(Modifier.requiredSize(900.dp, 600.dp)) {
                        NoteWorkspaceScreen(
                            notes = listOf(first, second),
                            onOpenNote = { opened = it.id },
                            onBackToList = {},
                            onClose = {},
                            onPickFile = {},
                        )
                    }
                }
            }
            onNodeWithText("没有打开的笔记").assertExists()
            // 未选中时正文窗格不存在：连列表里也没有第二段（预览只取首行）。
            onAllNodesWithText("第二篇深处", substring = true).assertCountEquals(0)
            onNodeWithText("第二篇").performClick()
            assertEquals("n2", opened)
        }

    /**
     * 窄窗口（手机、分屏一半）必须保持原来的单栏导航：
     * 选中笔记时只有详情，不出现列表与列表独有的导入按钮。
     */
    @OptIn(ExperimentalTestApi::class)
    @Test
    fun noteWorkspaceKeepsSingleColumnOnNarrowWindow() = runComposeUiTest {
        val note = NoteView(
            id = "n1",
            title = "桌面标题",
            bodyMd = "开头摘要\n\n正文深处的段落",
            currentRevision = 3,
        )
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                Box(Modifier.requiredSize(420.dp, 700.dp)) {
                    NoteWorkspaceScreen(
                        notes = listOf(note),
                        openedNote = note,
                        onOpenNote = {},
                        onBackToList = {},
                        onClose = {},
                        onPickFile = {},
                    )
                }
            }
        }
        onAllNodesWithText("选择 notes.json").assertCountEquals(0)
        onAllNodesWithText("桌面标题").assertCountEquals(1)
        onAllNodesWithText("正文深处的段落", substring = true).assertCountEquals(1)

        // 清空选中 = 单栏里的「返回列表」，列表重新出现。
        setContent {
            KnowFlickTheme(paperTheme = PaperTheme.RICE_PAPER) {
                Box(Modifier.requiredSize(420.dp, 700.dp)) {
                    NoteWorkspaceScreen(
                        notes = listOf(note),
                        onOpenNote = {},
                        onBackToList = {},
                        onClose = {},
                        onPickFile = {},
                    )
                }
            }
        }
        onNodeWithText("选择 notes.json").assertExists()
        onAllNodesWithText("正文深处的段落", substring = true).assertCountEquals(0)
    }

    /** AppIcons（669 行手写矢量图标）在桌面可解析为 ImageVector。 */
    @Test
    fun appIconsResolveOffAndroid() {
        assertTrue(AppIcons.Bookmarks.defaultWidth.value > 0f)
        assertTrue(AppIcons.AiChip.defaultHeight.value > 0f)
    }
}
