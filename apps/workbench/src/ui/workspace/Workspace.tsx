import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { KnowledgeCard } from "../../domain/card";
import { normalizePaperTheme, parseSettings, personalizationEnabled, type SettingsFile } from "../../domain/settings";
import { shortcutHint } from "../../domain/shortcuts";
import { requiresKey } from "../../domain/ingest";
import {
  dbBackfillMaterialFts,
  backupValidateR4,
  backupRestoreR4,
  backupRestoreMaterial,
  backupRestoreCard,
  backupRestoreArtifact,
  backupRestoreDeletedRecords,
  backupRestoreSnapshots,
  backupRestoreOcrCorrections,
  backupRestoreProperties,
  backupRestoreNoteMeta,
  backupRestoreNote,
  backupRestoreNoteHistory,
  backupValidateSubscriptions,
  backupRestoreSubscriptions,
  backupValidateMail,
  backupRestoreMail,
  backupValidateReviewHistory,
  backupRestoreReviewHistory,
  backupRestoreMedia,
  dbGetStats,
  exportCardsJson,
  dbListSubscriptions,
  dbDeleteSubscription,
  dbMarkSubscriptionPolled,
  reviewRecord,
  dbSaveSubscription,
  dbSearchMaterialsFts,
  fetchClip,
  asrModelStatus,
  asrTranscribe,
  projectList,
  projectMemberIndex,
  importDocument,
  loadStore,
  captureFragment,
  SEARCH_HISTORY_STORAGE_KEY,
  saveMedia,
  pickImageFile,
  readDroppedFile,
  pickAudioFile,
  pickExportPath,
  searchAttachmentTexts,
  enqueueOCR,
  type AttachmentHit,
  writeFileBytes,
  type Artifact,
  type DbStats,
  type Project,
  type RawMaterial,
} from "../../shell/store";
import { inShell } from "../../shell/platform";
import {
  entriesFor,
  filterEntries,
  filterByKnowledgeBase,
  makeMaterial,
  collectionNames,
  type Collection,
  type Entry,
} from "./model";
import {
  readWorkspace,
  readArtifacts,
  restoreBrowserMaterial,
  restoreBrowserCard,
  restoreBrowserArtifact,
  storeCard,
  storeCardList,
  storeMaterial,
  storePreferences,
} from "./repository";
import { downloadMarkdownVault } from "../../domain/markdownExport";
import { projectFactMembership } from "../../domain/reviewFacts";
import { downloadKfBackup, kfBackupBytes } from "../../domain/systemBackup";
import { backupArchiveArgs, backupReceipt, collectBackupSnapshot, readCurrentSettings } from "./backupCollect";
import { Icon, useSystemAppearance } from "./Icon";
import { EntryInspector } from "./EntryInspector";
import { CaptureDialog } from "./CaptureDialog";
import { FragmentCaptureDialog } from "./FragmentCaptureDialog";
import { SettingsPage } from "./SettingsPage";
import { pickAttachmentMedia, saveMailDigest } from "./readerCallbacks";
import { usePaneLayout } from "./usePaneLayout";
import { SubscriptionsView } from "./SubscriptionsView";
import { NotesView } from "./NotesView";
import type { NotesState } from "../../domain/note";
import type { Goal } from "../../shell/store";
import { e2eeDecryptBackup, isEncryptedBackup } from "../../shell/store";
import { activeGoals, ensureNoteFromMaterial, readLastImportReport, readNotes, saveLastImportReport } from "./repository";
import {
  indexNoteProjects,
  readReviewSchedule,
  writeReviewSchedule,
  type ReviewSchedule,
} from "../../domain/reviewReminder";
import { type ImportReport } from "../../domain/importReport";
import { MailboxView } from "./MailboxView";
import { ArtifactsView } from "./ArtifactsView";
import { AiPreviewDialog } from "./AiPreviewDialog";
import { AppDialogHost } from "./AppDialog";
import { aiTransformEntryAction, convertMaterialToCardAction, fetchEntryPageAction, saveEntryAction } from "./entryActions";
import { saveVoiceNoteAction, transcribeAudioFileAction } from "./mediaCaptureActions";
import { runBackupRestoreFlow } from "./backupRestoreRunner";
import { WorkspaceFeedbackHost, WorkspaceHeader } from "./WorkspaceChrome";
import { useReviewNotifications } from "./useReviewNotifications";
import { importFilesBatchAction, importNotesToCardsAction } from "./workspaceImportActions";
import { useSubscriptionAutoPoll } from "./useSubscriptionAutoPoll";
import { useWorkspaceBackgroundSync } from "./useWorkspaceBackgroundSync";
import { StatsView } from "./StatsView";
import { setSoundEffectsEnabled } from "../../shell/sounds";
import { InkPad, VoiceRecorder } from "./NotePads";
import { type InkDocument } from "../../domain/ink";
import { BatchBar } from "./BatchBar";
import { ListHeader } from "./ListHeader";
import { ListFilterBar } from "./ListFilterBar";
import { EntryList } from "./EntryList";
import { InboxFragmentsStrip } from "./InboxFragmentsStrip";
import { importOneFile as importOneFileCore } from "./importOne";
import { type MailDigestSource } from "../../domain/mail";
import { sourceInsights } from "../../domain/insights";
import { mailSyncDueAccounts } from "../../shell/mail";
import { pluginEnabledIn } from "../../domain/pluginSettings";
import { type Subscription } from "../../domain/subscription";
import { saveSnapshot } from "../../shell/store";
import { useModalFocus } from "./useModalFocus";
import { dbLibrarySignature } from "../../shell/store";
import "./workspace.css";
import { userError } from "./userError";
import { useSearchHistory } from "./useSearchHistory";
import { useSubscriptionActions } from "./useSubscriptionActions";
import { inkSavedNotice, saveInkMaterial } from "./inkNote";
import { archiveDisposition, archiveNotice } from "./batchArchive";
import { ReaderEmpty } from "./ReaderEmpty";
import { AppsHubView } from "./AppsHubView";
import { reportLines } from "../../domain/importReport";
import { APPS_SUBPAGES, PAGE_TITLES, type WorkspacePage as Page } from "./workspaceRoutes";
import { WorkspaceSidebar } from "./WorkspaceSidebar";
import { useWorkspaceShortcuts } from "./useWorkspaceShortcuts";
import { ModuleDisabledNotice } from "./ModuleDisabledNotice";
import { QuizPage } from "./QuizPage";
import { useAttachmentMatch } from "./useAttachmentMatch";

const Briefing = lazy(() => import("../BrainViews").then((m) => ({ default: m.BriefingView })));
const ReviewFactsView = lazy(() => import("./ReviewFactsView").then((m) => ({ default: m.ReviewFactsView })));
const ProfileGovernanceView = lazy(() => import("./ProfileGovernanceView").then((m) => ({ default: m.ProfileGovernanceView })));
const GoalsView = lazy(() => import("./GoalsView").then((m) => ({ default: m.GoalsView })));
const FeedsView = lazy(() => import("./FeedsView").then((m) => ({ default: m.FeedsView })));
const ExamPrepView = lazy(() => import("./ExamPrepView").then((m) => ({ default: m.ExamPrepView })));
const PracticeView = lazy(() => import("./PracticeView").then((m) => ({ default: m.PracticeView })));
const MeetingView = lazy(() => import("./MeetingView").then((m) => ({ default: m.MeetingView })));
const MediaStorageView = lazy(() => import("./MediaStorageView").then((m) => ({ default: m.MediaStorageView })));
const FragmentsInboxView = lazy(() => import("./FragmentsInboxView").then((m) => ({ default: m.FragmentsInboxView })));
const ProjectsView = lazy(() => import("./ProjectsView").then((m) => ({ default: m.ProjectsView })));
const CreativeView = lazy(() => import("./CreativeView").then((m) => ({ default: m.CreativeView })));
const Assistant = lazy(() => import("../BrainViews").then((m) => ({ default: m.BrainAssistantDrawer })));
const Quiz = lazy(() => import("../StudyViews").then((m) => ({ default: m.QuizView })));
const ReviewOverviewPanel = lazy(() => import("../StudyViews").then((m) => ({ default: m.ReviewOverviewPanel })));

export function Workspace() {
  const [materials, setMaterials] = useState<RawMaterial[]>([]);
  const [cards, setCards] = useState<KnowledgeCard[]>([]);
  const [file, setFile] = useState<SettingsFile>(() => parseSettings(null));
  const ocrEnabled = pluginEnabledIn(file.raw, "official-image-ocr");
  const [apiKey, setApiKey] = useState("");
  // 备份口令：上传前加密与恢复解密共用。只在本次会话里有效，不落盘。
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [dir, setDir] = useState("");
  const [page, setPage] = useState<Page>("inbox");
  const [fragmentsFrom, setFragmentsFrom] = useState<"inbox" | "apps">("inbox");
  const [selectedId, setSelectedId] = useState("");
  const [query, setQuery] = useState("");
  // 最近搜索（批 2-C2 抽成 useSearchHistory）：见 setNotice 声明之后。
  // （edited / writes 两个 ref 随 state 一起搬进 useSearchHistory）
  // T13（G01）：知识库范围——「选定知识库 → 搜原文」这一步此前没有界面入口。
  const [kbScope, setKbScope] = useState<string>("");
  const [tag, setTag] = useState("");
  const [source, setSource] = useState("all");
  const [capture, setCapture] = useState(false);
  const [fragmentCapture, setFragmentCapture] = useState(false);
  const [notesReloadToken, setNotesReloadToken] = useState(0);
  const [notePad, setNotePad] = useState<"ink" | "voice" | null>(null);
  const [notesState, setNotesState] = useState<NotesState>({ notes: [], knowledgeBases: [], membership: {} });
  const [notesLoaded, setNotesLoaded] = useState(false);
  const [notesReadStatus, setNotesReadStatus] = useState<"loading" | "ready" | "error">("loading");
  const updateNotesState = useCallback((state: NotesState) => {
    setNotesState(state);
    setNotesLoaded(true);
    setNotesReadStatus("ready");
  }, []);
  const [goalsState, setGoalsState] = useState<Goal[]>([]);
  // 项目列表与「笔记 → 项目」归属索引：复盘限定项目范围时要用。
  const [projectsState, setProjectsState] = useState<Project[]>([]);
  const [noteProjectIndex, setNoteProjectIndex] = useState<Map<string, string[]>>(new Map());
  const [projectIndexStatus, setProjectIndexStatus] = useState<"loading" | "ready" | "error" | "unavailable">("loading");
  const [lastImportReport, setLastImportReport] = useState<ImportReport | null>(null);
  // 手写/语音面板是手写的 div（不是原生 <dialog>），没有浏览器自带的焦点陷阱
  // 与 Escape 处理——实测 Tab 进不去、Escape 无效。用这个钩子补上。
  const notePadRef = useRef<HTMLDivElement | null>(null);
  const closeNotePad = useCallback(() => setNotePad(null), []);
  useModalFocus(notePad !== null, closeNotePad, notePadRef);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  // 长操作（AI 归纳、转写、导入）要让用户看见「在做什么」，而不只是按钮变灰。
  const [busyLabel, setBusyLabel] = useState("");
  const [error, setErrorText] = useState("");
  // 错误提示条上的「重新读取」只对**读取失败**有意义。导入/转换/导出/恢复失败时
  // 挂那个按钮会误导：用户点了只会重载库，与他的问题无关，还打断当前操作。
  const [errorIsReloadable, setErrorIsReloadable] = useState(false);
  // 报错统一走这里：默认**不提供**「重新读取」——那个按钮只对读取失败有意义。
  const setError = useCallback((message: string) => {
    setErrorText(message);
    setErrorIsReloadable(false);
  }, []);
  const [notice, setNotice] = useState("");
  // 高风险操作回执（备份 / 恢复 / 批量转换）不自动消失，避免范围警告或失败汇总被 4 秒定时器吞掉。
  const [stickyNotice, setStickyNotice] = useState("");
  // 最近搜索（批 2-C2）：4 个 state + 4 个 ref 收敛进 useSearchHistory，
  // 三条不变量（写盘串行、edited 后不许迟到加载覆盖、失败只通知）都在那里自证。
  // notify 用 useCallback 包一层，避免每次渲染都传新函数、把 hook 里的 callback 反复重建。
  const notifySearchHistory = useCallback((message: string) => setNotice(message), []);
  const searchHistoryState = useSearchHistory(dir, notifySearchHistory);
  const searchHistory = searchHistoryState.history;
  const [preview, setPreview] = useState<KnowledgeCard[]>([]);
  const [previewSelectedIds, setPreviewSelectedIds] = useState<Set<string>>(new Set());
  const [previewSource, setPreviewSource] = useState<RawMaterial | null>(null);
  const [visibleCount, setVisibleCount] = useState(60);
  const [indexedMaterialIds, setIndexedMaterialIds] = useState<ReadonlySet<string>>(new Set());
  // 附件正文命中（P1-3）：素材列表按 materialId 归并，详情里用它定位到具体页码。
  const [indexedAttachmentHits, setAttachmentHits] = useState<AttachmentHit[]>([]);
  // 附件命中派生（批 2-C2 抽取）：OCR 开关关掉时 OCR 命中要从列表里滤掉——
  // 否则关掉功能还能搜到图内文字，用户会以为开关没生效。
  const { attachmentHits, matchedMaterialIds, matchedNoteIds } = useAttachmentMatch(
    indexedMaterialIds,
    indexedAttachmentHits,
    ocrEnabled,
  );
  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  // The mail summary lives here so jumping to an original mail (which leaves the
  // mailbox page) does not throw away an unsaved result.
  const [mailDigest, setMailDigest] = useState<{ text: string; sources: MailDigestSource[]; saved: boolean } | null>(null);
  const [mailDigestTitle, setMailDigestTitle] = useState("邮件整理摘要");
  const [personalizationOn, setPersonalizationOn] = useState(() => personalizationEnabled(file.raw));
  // 批量选择：⌘/Ctrl 点击追加或取消，普通点击仍是单选。
  // 用 Set 而不是数组，是为了让「是否已选」判断不随选中项数量变慢。
  const [batchIds, setBatchIds] = useState<ReadonlySet<string>>(() => new Set());
  // 产物在多个页面都要用（产物库、问答作为回答依据），状态提到这里统一加载。
  const [artifacts, setArtifacts] = useState<Artifact[]>([]);
  // 统计：桌面端走 SQLite 的 db_get_stats；浏览器体验没有这层表，用内存数据算同样的指标。
  const [stats, setStats] = useState<DbStats | null>(null);
  useEffect(() => {
    let active = true;
    void (async () => {
      try {
        if (inShell()) {
          const result = await dbGetStats(dir);
          if (active) setStats(result);
        } else {
          const now = Date.now();
          const cardList = cards;
          const materialList = materials;
          const due = cardList.filter((card) => {
            if (card.lastReviewedAt === null) return card.seenAt !== null;
            const days = card.intervalDays > 1 ? card.intervalDays : card.masteryLevel >= 2 ? 7 : card.masteryLevel === 1 ? 3 : 1;
            return now - card.lastReviewedAt >= days * 86400000;
          }).length;
          if (active) {
            setStats({
              totalCards: cardList.length,
              totalMaterials: materialList.length,
              inboxMaterials: materialList.filter((m) => m.inboxStatus === "inbox").length,
              favoriteCards: cardList.filter((c) => c.isFavorite).length,
              seenCards: cardList.filter((c) => c.seenAt !== null).length,
              dueCards: due,
            });
          }
        }
      } catch {
        if (active) setStats(null);
      }
    })();
    return () => { active = false; };
  }, [dir, cards, materials]);
  // 音效开关是跨端共享设置；工作台此前只解析不使用，等于开关失效。
  useEffect(() => {
    setSoundEffectsEnabled(file.settings.soundEffectsEnabled !== false);
  }, [file.settings.soundEffectsEnabled]);
  // 设分类用界面内输入，不用 window.prompt：原生弹窗样式与整套界面割裂，
  // 还会挡住下面的列表。
  const [batchCategory, setBatchCategory] = useState<string | null>(null);
  const layout = usePaneLayout(selectedId !== "");
  const navToggleRef = useRef<HTMLButtonElement>(null);
  const returnNavFocusRef = useRef(false);
  const navRef = useRef<HTMLElement>(null);
  const readerRef = useRef<HTMLElement>(null);
  const workspaceRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const importRef = useRef<HTMLInputElement>(null);
  const closeNavigation = () => {
    if (layout.navMode !== "overlay") return;
    returnNavFocusRef.current = true;
    layout.closeNavOverlay();
  };
  const toggleNavigation = () => {
    if (layout.navMode === "overlay") { closeNavigation(); return; }
    if (layout.navShown && navRef.current?.contains(document.activeElement)) returnNavFocusRef.current = true;
    layout.toggleNav();
  };
  useEffect(() => {
    if (!layout.navShown && returnNavFocusRef.current) { returnNavFocusRef.current = false; navToggleRef.current?.focus(); }
  }, [layout.navShown]);
  const [searchFocusRequest, setSearchFocusRequest] = useState(0);
  const focusSearch = () => {
    closeNavigation();
    layout.showList();
    setSearchFocusRequest(request => request + 1);
  };
  useEffect(() => {
    if (searchFocusRequest) searchRef.current?.focus();
  }, [searchFocusRequest]);
  useEffect(() => {
    if (layout.navMode === "overlay") {
      navRef.current?.focus({ preventScroll: true });
    }
  }, [layout.navMode]);
  // 桌面壳里没有「浏览器下载」这回事：Blob 下载在 WebView 里不会落盘。
  // 所以壳内走 Go 的备份导出 + 原生保存框，浏览器体验保留原下载路径。
  const exportBackup = async (detailed: boolean) => {
    if (inShell()) {
      const dest = await pickExportPath(`KnowFlick-备份-${new Date().toISOString().slice(0, 10)}.kfbackup`);
      if (!dest) return;
      const [snapshot, currentFile] = await Promise.all([collectBackupSnapshot(dir), readCurrentSettings(dir)]);
      const bytes = kfBackupBytes(...backupArchiveArgs(snapshot, currentFile));
      await writeFileBytes(dest, bytes);
      setStickyNotice(`已导出备份：${dest}`);
      return;
    }
    // 附件字节必须随包带走，所以导出是异步的；取附件失败只丢附件，不能让整份备份导不出来。
    const [snapshot, currentFile] = await Promise.all([collectBackupSnapshot(dir), readCurrentSettings(dir)]);
    downloadKfBackup(...backupArchiveArgs(snapshot, currentFile));
    setStickyNotice(backupReceipt(snapshot, detailed ? { detailed: true } : undefined));
  };
  // 「笔记转知识卡」与「导入文件」是两种意图：前者把攒下的笔记变成可复习的卡，
  // 后者把文件收进收件箱。分开入口，用户不必猜。
  const notesRef = useRef<HTMLInputElement>(null);
  const restoreRef = useRef<HTMLInputElement>(null);
  const previewRef = useRef<HTMLDialogElement>(null);
  const revision = useRef(0);
  const systemAppearance = useSystemAppearance();

  /**
   * 导出与安卓端同格式的 cards.json。
   *
   * ADR-0002 §3 承诺「两套共享同一份 cards.json，拷过去就能打开」。
   * 命令与导出逻辑都早就有了，但界面上没有入口——用户根本拿不到这份文件。
   */
  const exportCardsJsonForAndroid = async (libraryDir: string) => {
    try {
      const dest = await pickExportPath("cards.json");
      if (!dest) return;
      await exportCardsJson(libraryDir, dest);
      setNotice(`已导出 cards.json：${dest}。把它放到安卓端的数据目录即可打开。`);
    } catch (err) {
      setError(`导出 cards.json 失败：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  /**
   * 项目列表与「笔记 → 项目」归属索引（R4/D09 项目范围用）。
   *
   * 读取失败不阻断主界面——但也不猜：拿不到归属时，复盘的范围筛选
   * 只会少列提醒，不会把别的项目的内容算进来。
   */
  useEffect(() => {
    let active = true;
    void (async () => {
      if (!inShell()) {
        if (active) { setProjectsState([]); setNoteProjectIndex(new Map()); setProjectIndexStatus("unavailable"); }
        return;
      }
      setProjectsState([]);
      setNoteProjectIndex(new Map());
      setProjectIndexStatus("loading");
      try {
        const [list, index] = await Promise.all([projectList(false, dir), projectMemberIndex(dir)]);
        if (!active) return;
        setProjectsState(list);
        setNoteProjectIndex(indexNoteProjects(index));
        setProjectIndexStatus("ready");
      } catch {
        if (active) { setProjectsState([]); setNoteProjectIndex(new Map()); setProjectIndexStatus("error"); }
      }
    })();
    return () => { active = false; };
  }, [dir, page]);

  /** 产物供产物库与问答共用；读取失败不阻塞主界面。 */
  useEffect(() => {
    let active = true;
    void (async () => {
      try {
        const list = await readArtifacts(dir);
        if (active) setArtifacts(list.filter((item) => !item.isDeleted));
      } catch {
        if (active) setArtifacts([]);
      }
    })();
    return () => { active = false; };
  }, [dir]);

  const searchHistoryRef = useRef(searchHistoryState);
  searchHistoryRef.current = searchHistoryState;

  const load = useCallback(async (quiet = false) => {
    const current = ++revision.current;
    if (!quiet) { setLoading(true); setError(""); }
    try {
      const data = await readWorkspace();
      if (current !== revision.current) return;
      setMaterials(data.materials);
      setCards(data.cards);
      setFile(data.file);
      // 侧栏笔记计数也从权威层取——界面缓存要等用户点开笔记页才有数据，
      // 冷启动会显示 0（与 KF-001 同类：导出已经改为权威采集，这里补计数）。
      setNotesLoaded(false);
      setNotesReadStatus("loading");
      void readNotes(data.dir).then((state) => {
        if (current === revision.current) {
          setNotesState(state);
          setNotesLoaded(true);
          setNotesReadStatus("ready");
        }
      }).catch(() => {
        if (current === revision.current) setNotesReadStatus("error");
        /* 未读取成功时不推断知识库归属。 */
      });
      setApiKey(data.apiKey);
      setDir(data.dir);
      // 迟到的加载不能撤销用户已经做过的清空/删除（判断搬进 useSearchHistory）。
      searchHistoryRef.current.adoptFromLibrary(data.searchHistory);
      setLastImportReport(await readLastImportReport(data.dir));
      try { setGoalsState(await activeGoals(data.dir)); } catch { /* 目标读取失败不阻断 */ }
    } catch (e) {
      if (current === revision.current) {
        setErrorText(`读取知识库失败：${String(e)}`);
        setErrorIsReloadable(true);
      }
    } finally {
      if (current === revision.current) setLoading(false);
    }
  }, [setError]);

  useEffect(() => {
    const revRef = revision;
    void load();
    return () => {
      revRef.current++;
    };
  }, [load]);

  // 页面切换时把当前导航行滚进可视区。「应用」段在滚动区里，小窗口下会被
  // 藏住——此前靠「点击的按钮获焦点后浏览器自动滚动」兜着，程序化导航
  // （快捷键、深链接）兜不住；CI 的 Linux 字体行高更大时点击路径也红过
  // （workspace_ui_smoke「小窗口下知识测验仍可见」）。这里把保证做实。
  useEffect(() => {
    const row = workspaceRef.current?.querySelector<HTMLElement>('.ws-nav-row[aria-current="page"]');
    row?.scrollIntoView({ block: "nearest" });
  }, [page, layout.navShown]);

  useEffect(() => {
    const changed = () => { void load(true); };
    const storageChanged = (e: StorageEvent) => {
      if (e.key === "knowflick.workspace.v1" || e.key === SEARCH_HISTORY_STORAGE_KEY) changed();
    };
    window.addEventListener("knowflick:library-changed", changed);
    window.addEventListener("storage", storageChanged);
    return () => {
      window.removeEventListener("knowflick:library-changed", changed);
      window.removeEventListener("storage", storageChanged);
    };
  }, [load]);

  useEffect(() => {
    if (preview.length && previewRef.current && !previewRef.current.open) {
      previewRef.current.showModal();
    }
  }, [preview]);

  const collection: Collection = ["inbox", "library", "favorites", "archive"].includes(page)
    ? (page as Collection)
    : "library";
  const isCollection = ["inbox", "library", "favorites", "archive"].includes(page);

  // 老库升级后 fts_materials 可能是空的：启动时补一次索引（幂等，已同步过的不会再插）。
  // 放在这里而不是每次检索里，避免输入延迟随库规模变化。
  useEffect(() => {
    if (!inShell()) return;
    void dbBackfillMaterialFts(dir).catch((err) => {
      console.warn("素材全文索引补齐跳过:", err);
    });
  }, [dir]);

  // 桌面端：查询非空时去 SQLite 的 fts_materials 拿一次命中集合（持久化跨素材全文索引）。
  // 浏览器体验模式没有这层索引，效果退化为内存子串匹配。
  useEffect(() => {
    const trimmed = query.trim();
    if (!inShell() || !trimmed) {
      setIndexedMaterialIds(new Set());
      setAttachmentHits([]);
      return;
    }
    let cancelled = false;
    const timer = window.setTimeout(() => {
      void dbSearchMaterialsFts(trimmed, 500, dir)
        .then((hits) => {
          if (!cancelled) setIndexedMaterialIds(new Set(hits.map((m) => m.id)));
        })
        .catch(() => {
          if (!cancelled) setIndexedMaterialIds(new Set());
        });
      // 附件里命中的文字同样算这条素材命中（P1-3）：只搜标题/正文会漏掉「在 PDF 第几页」这种问题。
      void searchAttachmentTexts(trimmed, 20)
        .then((hits) => {
          if (!cancelled) setAttachmentHits(hits);
        })
        .catch(() => {
          if (!cancelled) setAttachmentHits([]);
        });
    }, 120);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [query, dir, ocrEnabled]);

  const insights = useMemo(
    () => (personalizationOn ? sourceInsights({ materials, cards }).ranked : []),
    [materials, cards, personalizationOn]
  );

  // 笔记 id → 所属库 id 列表（知识库范围过滤用；membership 的键是 `${kbId}\n${noteId}`）
  const noteKbIndex = useMemo(() => {
    const index: Record<string, string[]> = {};
    for (const key of Object.keys(notesState.membership)) {
      const sep = key.indexOf("\n");
      if (sep <= 0) continue;
      const kbId = key.slice(0, sep);
      const noteId = key.slice(sep + 1);
      (index[noteId] ??= []).push(kbId);
    }
    return index;
  }, [notesState.membership]);

  const brainProjectScopesStatus = projectIndexStatus === "ready" ? notesReadStatus : projectIndexStatus;
  const brainProjectKnowledgeScopes = useMemo(() => {
    if (projectIndexStatus !== "ready" || notesReadStatus !== "ready") return undefined;
    return Object.fromEntries(projectsState.map((project) => {
      const membership = projectFactMembership([project.id], notesState.notes, cards, noteProjectIndex);
      return [project.id, {
        cardIds: [...membership.cardIds].sort(),
        noteIds: [...membership.noteIds].sort(),
      }];
    }));
  }, [projectIndexStatus, notesReadStatus, projectsState, notesState.notes, cards, noteProjectIndex]);

  const reviewProjectContext = useCallback((card: KnowledgeCard) => {
    if (projectIndexStatus !== "ready" || !notesLoaded) return { projectIds: [], complete: false };
    if (!card.materialId) return { projectIds: [], complete: true };
    const sourceNotes = notesState.notes.filter((note) => !note.isDeleted && note.sourceMaterialId === card.materialId);
    const projectIds = [...new Set(sourceNotes.flatMap((note) => noteProjectIndex.get(note.id) ?? []))].sort();
    return { projectIds, complete: true };
  }, [projectIndexStatus, notesLoaded, notesState.notes, noteProjectIndex]);

  const persistReview = async (next: KnowledgeCard[], event?: import("../../domain/reviewHistory").ReviewEvent) => {
    if (event) {
      const card = next.find((item) => item.id === event.cardId);
      if (!card) throw new Error("复习后的卡片缺失，未保存评分");
      await reviewRecord(card, event, dir);
    } else {
      await storeCardList(next, dir);
    }
    setCards(next);
  };

  const entries = useMemo(
    () => entriesFor(materials, cards, collection, notesState.notes),
    [materials, cards, collection, notesState.notes]
  );
  const filtered = useMemo(
    () =>
      filterByKnowledgeBase(
        filterEntries(entries, query, tag, source, matchedMaterialIds, matchedNoteIds),
        kbScope || null,
        noteKbIndex
      ),
    [entries, query, tag, source, matchedMaterialIds, matchedNoteIds, kbScope, noteKbIndex]
  );

  useEffect(() => setVisibleCount(60), [page, query, tag, source]);
  // 换筛选后旧选择多半已经不可见，直接清掉，避免误操作看不见的条目。
  useEffect(() => { setBatchIds(new Set()); }, [page, query, tag, source]);

  const selected = filtered.find((e) => e.id === selectedId) ?? filtered[0];
    /**
     * 键盘光标的**当前**位置（ref，不是 state）。
     *
     * 为什么不用渲染快照算：方向键处理器闭包里的 `filtered` / `selected`
     * 是上一次渲染的快照。连按方向键时 React 未必来得及重渲染——
     * 每次按键都基于同一个旧 `selected` 算 index，于是 index 每次只 +1，
     * 快速按 63 下只走了 1 格，列表还停在首批 60 条以内。
     * 机器负载高时更容易复现：实测门禁里会随机报「键盘浏览超出首批」失败。
     *
     * 用 ref 存位置让连按能累加；渲染真正完成后由下面的 effect 校准回真值。
     */
    const cursorIndexRef = useRef(0);
  /** 批量栏只对知识卡开放：素材归到收件箱的归档语义里，不在这里批量处理。 */
  const batchCards = cards.filter((card) => batchIds.has(card.id));
  const batchMaterials = materials.filter((material) => batchIds.has(material.id));

  useWorkspaceShortcuts({
    page,
    loading,
    busy,
    isCollection,
    filtered,
    selected,
    layout,
    workspaceRef,
    readerRef,
    cursorIndexRef,
    setPage,
    setCapture,
    setVisibleCount,
    setBatchIds,
    setSelectedId,
    closeNavigation,
    toggleNavigation,
    focusSearch,
  });
  // 分类按「用得多的在前」排，同量再按名称；纯字母序对使用频率没有信息量。
  const tagCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const card of cards) {
      for (const tag of [card.category, ...(card.tags ?? [])]) {
        if (!tag) continue;
        counts.set(tag, (counts.get(tag) ?? 0) + 1);
      }
    }
    return counts;
  }, [cards]);
  const tags = useMemo(
    () =>
      [...tagCounts.entries()]
        .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "zh-Hans-CN"))
        .map(([tag]) => tag),
    [tagCounts]
  );
  const reviewEnabled = file.raw.reviewPluginEnabled === true;
  const asrEnabled = pluginEnabledIn(file.raw, "official-speech-asr");
  // 官方模块开关（T09，收口审计 KF-012）：开关必须改变**执行**，不只是隐藏入口。
  const sniffEnabled = pluginEnabledIn(file.raw, "official-inbox-sniff");
  const docExtractorEnabled = pluginEnabledIn(file.raw, "official-doc-extractor");
  const briefEnabled = pluginEnabledIn(file.raw, "official-cognitive-brief");
  const mcpServerEnabled = pluginEnabledIn(file.raw, "official-mcp-server");

  let aiReady = false;
  try {
    aiReady = !requiresKey(file.settings.baseURL) || !!apiKey.trim();
  } catch {
    aiReady = false;
  }

  const counts: Record<Collection, number> = {
    inbox: materials.filter((m) => m.inboxStatus === "inbox").length,
    library: materials.length + cards.length,
    favorites: cards.filter((c) => c.isFavorite).length,
    archive: materials.filter((m) => m.inboxStatus !== "inbox").length,
  };

  const updateMaterial = async (m: RawMaterial) => {
    await storeMaterial(m, dir);
    setMaterials((old) => [m, ...old.filter((x) => x.id !== m.id)]);
  };
  const updateCard = async (c: KnowledgeCard) => {
    await storeCard(c, dir);
    setCards((old) => [c, ...old.filter((x) => x.id !== c.id)]);
  };
  const act = async (action: () => Promise<void>, label = "正在处理…") => {
    if (busy) return;
    setBusy(true);
    setBusyLabel(label);
    setError("");
    setNotice("");
    try {
      await action();
    } finally {
      setBusy(false);
      setBusyLabel("");
    }
  };
  // 以下四个只是把 useSearchHistory 的接口换个本地名字，
  // 保证调用点一行都不用改（拆分期间不改行为）。
  const persistSearchHistory = searchHistoryState.persist;
  const rememberSearch = searchHistoryState.remember;
  const forgetSearch = searchHistoryState.forget;
  const clearSearchHistory = searchHistoryState.clear;
  /**
   * 对多选的知识卡执行一次操作。
   *
   * 只作用于卡片：素材是原始记录，归档走收件箱语义，不能在这里批量抹掉。
   * 素材被选中时批量栏不出现，避免给一个「删素材」的假入口。
   */
  const runOnSelectedCards = async (label: string, apply: (card: KnowledgeCard) => KnowledgeCard) => {
    const ids = new Set(batchIds);
    if (ids.size === 0) return;
    await act(async () => {
      const next = cards.map((card) => (ids.has(card.id) ? apply(card) : card));
      await storeCardList(next, dir);
      setCards(next);
      setBatchIds(new Set());
      setBatchCategory(null);
      setNotice(`${label}：已处理 ${ids.size} 张卡片`);
    });
  };

  /**
   * 对多选的素材批量归档。
   *
   * 素材是原始记录，不提供硬删除——归档（processed）已经是"处理过了"的语义，
   * 删掉原始记录等于把知识卡的回溯链断掉。
   */
  // 批量归档（批 2-C2 第五步）：范围规则抽成纯函数 batchArchive.ts，
  // 「只归档仍处于 inbox 的条目」这条边界在那里有用例钉住。
  const archiveSelectedMaterials = async () => {
    const selected = new Set(batchIds);
    const disposition = archiveDisposition(materials, selected, Date.now());
    if (disposition.kind === "none") return;
    // 三种处境分开处理（见 batchArchive.archiveDisposition）：
    // 「选了但都已在归档区」必须清选择并说明，否则用户会反复点而不知道为什么不生效。
    if (disposition.kind === "all-already-archived") {
      setBatchIds(new Set());
      setNotice(archiveNotice(disposition) ?? "");
      return;
    }
    await act(async () => {
      for (const material of disposition.targets) {
        await updateMaterial(material);
      }
      setBatchIds(new Set());
      // 回执报**实际归档**条数，不是选中条数（archiveNotice 负责这一条）。
      setNotice(archiveNotice(disposition) ?? "");
    });
  };

  const navigate = (next: Page) => {
    setNotice("");
    setBatchIds(new Set());
    searchHistoryState.setOpen(false);
    if (next === "fragments") {
      setFragmentsFrom(page === "apps" ? "apps" : "inbox");
    }
    setPage(next);
    setTag("");
    setQuery("");
    setSelectedId("");
    setSource("all");
    layout.resetCompactList();
    closeNavigation();
  };
  const closeCapture = () => {
    setCapture(false);
    addRef.current?.focus();
  };

  const saveEntry = async (entry: Entry, title: string, text: string, category: string, entryTags: string[]) =>
    act(() => saveEntryAction(entry, title, text, category, entryTags, { updateMaterial, updateCard, setNotice }));

  const convert = async (entry: Entry) =>
    act(() => convertMaterialToCardAction(entry, { cards, updateCard, updateMaterial, navigate, setSelectedId, setSource, setNotice }));

  const aiTransform = async (entry: Entry) =>
    act(() => aiTransformEntryAction(entry, { settings: file.settings, apiKey, setPreview, setPreviewSelectedIds, setPreviewSource }), "正在调用模型提炼知识卡…");

  const fetchPage = async (entry: Entry) =>
    act(() => fetchEntryPageAction(entry, { inShell, sniffEnabled, fetchClip, updateMaterial, saveSnapshot, setNotice }));

  /**
   * 批量导入：逐个文件处理，一个失败不影响其余。
   *
   * 之前任何一处 `throw` 都会中止整批——选十个文件、其中一个是 .png，
   * 前面已经导入的留下、后面的全不处理，用户只看到一句错误。现在改成
   * 收集每个文件的结果，最后给一条「成功 / 跳过 / 失败」的汇总，
   * 失败项逐条说明原因。
   */
  /**
   * 把笔记文件（Markdown / JSON）转成知识卡。
   *
   * 与「导入文件」的区别：导入文件把内容收进收件箱当素材；这里直接把
   * 攒下的笔记拆成可复习的原子卡——笔记软件最该有的能力。
   */
  const importNotesToCards = (files: FileList | File[]) =>
    importNotesToCardsAction(files, { act, updateCard, navigate, setSource, setNotice, setStickyNotice, setError });

  const importFiles = (files: FileList | File[]) =>
    importFilesBatchAction(files, {
      dir,
      materials,
      act,
      importOneFile,
      navigate,
      saveLastImportReport,
      setLastImportReport,
      setNotice,
      setError,
    });

  /**
   * 单个文件的导入主体已搬到 `importOne.ts`（批 2-C2 第三十一步）。
   *
   * 这里只做**接线**：把 IO 与平台事实作为端口注入，规则与分支顺序全在那边（有直接用例）。
   * 之所以必须注入而不是让那边自己 import：`updateMaterial` / `saveMedia` / `enqueueOCR`
   * 都经 `shell/store` 门面，界面层直接依赖它会被 `check_data_entry` 拦下。
   */
  const importOneFile = async (f: File, ok: string[], skipped: string[], seen: Set<string>, nearDupeHints: string[]) =>
    importOneFileCore(f, { ok, skipped, seen, nearDupeHints }, {
      inShell,
      dir,
      ocrEnabled,
      docExtractorEnabled,
      materials,
      saveMedia,
      updateMaterial,
      updateCard,
      importDocument,
      setMaterials,
      enqueueOCR,
      reportAutoEnqueueFailure: (message) => console.warn(message),
    });
  // 订阅四件事（批 2-C2 第三步）：抽成 useSubscriptionActions，
  // 两条约定（只存桌面 SQLite、删除是硬删除）写进了那个模块的签名与注释。
  const subscriptionActions = useSubscriptionActions({
    dir,
    materials,
    storeMaterial: async (m) => { await updateMaterial(m as RawMaterial); },
    act: (action) => act(action),
    setBusyLabel,
    setNotice,
    setSubscriptions,
    saveSubscription: dbSaveSubscription,
    deleteSubscription: dbDeleteSubscription,
    markPolled: dbMarkSubscriptionPolled,
    fetchClip: async (url) => fetchClip(url),
    inShell,
    now: () => Date.now(),
  });
  const addSubscription = subscriptionActions.add;
  const toggleSubscription = subscriptionActions.toggle;
  const removeSubscription = subscriptionActions.remove;
  const pollSubscription = subscriptionActions.poll;

  useSubscriptionAutoPoll({
    dir,
    busy,
    inShell,
    subscriptions,
    listSubscriptions: dbListSubscriptions,
    setSubscriptions,
    pollSubscription,
    setNotice,
  });

  /**
   * 语音导入：选一个音频文件 → 本地 Whisper 转写 → 落成收件箱素材。
   *
   * 转写文本同时作为正文与标题来源；不在这里顺手调用大模型出卡——
   * 转写只是入口，要不要提炼由用户在素材页决定。
   */
  /**
   * 读出本机附件字节，供打包带走。
   *
   * 只在桌面端有读取能力；单条失败（文件被移动、权限）只跳过那一条，
   * 不能让整份备份导不出来。
   */
  /** 手写笔记：笔迹存成素材附件（JSON），标题自动生成，进收件箱等整理。 */
  // 手写笔记落库（批 2-C2 第四步）：抽成 inkNote.ts 的纯函数，
  // 两条判定（浏览器只在页面存储 vs 桌面真落盘、失败给可操作中文原因）在那里有断言。
  const saveInkNote = async (doc: InkDocument): Promise<void> => {
    await saveInkMaterial(doc, {
      dir,
      inShell,
      saveMedia: (_kind, mime, bytes, d) => saveMedia("ink", mime, bytes, d),
      storeMaterial: async (m) => { await updateMaterial(m as RawMaterial); },
    });
    setNotePad(null);
    navigate("inbox");
    setNotice(inkSavedNotice(doc.strokes.length, inShell()));
  };

  /** 语音笔记：先存音频，再尝试本地转写；转写失败不影响笔记本身。 */
  const saveVoiceNote = (blob: Blob, durationMs: number) =>
    saveVoiceNoteAction(blob, durationMs, {
      dir,
      inShell,
      asrEnabled,
      rawSettings: file.raw,
      saveMedia: (_kind, mime, bytes, d) => saveMedia("audio", mime, bytes, d),
      asrModelStatus,
      asrTranscribe,
      updateMaterial: (material) => updateMaterial(material as RawMaterial),
      closeNotePad: () => setNotePad(null),
      navigate,
      setNotice,
    });

  const transcribeAudio = async () => {
    await act(() =>
      transcribeAudioFileAction({
        inShell,
        asrEnabled,
        rawSettings: file.raw,
        setBusyLabel,
        pickAudioFile,
        asrModelStatus,
        asrTranscribe,
        updateMaterial: (material) => updateMaterial(material as RawMaterial),
        navigate,
        setNotice,
      }),
    );
  };

  // 简报/问答/复习是 lazy chunk，首次点开要等下载。空闲时先取回，
  // 把「正在加载…」从用户路径上挪走（失败无所谓，真打开时还会再请求）。
  useEffect(() => {
    const prefetch = () => {
      void import("../BrainViews").catch(() => {});
      void import("../StudyViews").catch(() => {});
    };
    const idle = window.requestIdleCallback ?? ((cb: IdleRequestCallback) => window.setTimeout(cb, 1200));
    const handle = idle(prefetch);
    return () => {
      if (window.cancelIdleCallback) window.cancelIdleCallback(handle as number);
      else window.clearTimeout(handle as number);
    };
  }, []);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(""), 4000);
    return () => window.clearTimeout(timer);
  }, [notice]);

  /**
   * 从 `.kfbackup` 恢复：同 id 的不同记录报告冲突并保留本地数据；
   * 设置只在备份里带了 settings.json 时替换，附件与数据库分别报告失败。
   *
   * 流程：先只读解析与校验（坏包直接报错、不弹无效确认），再展示结构化恢复预览
   * （来源/时间/格式版本/条数/是否替换设置/范围警告）经用户确认后才开始写入。
   */
  const restoreFromBackup = async (picked: FileList | File[] | null) => {
    const chosen = picked?.[0];
    if (!chosen) return;
    let writesStarted = false;
    try {
      await act(() =>
        runBackupRestoreFlow(chosen, {
          dir,
          backupPassphrase,
          inShell,
          setBusyLabel,
          setError,
          setStickyNotice,
          isEncryptedBackup,
          decryptBackup: e2eeDecryptBackup,
          validateR4: backupValidateR4,
          validateSubscriptions: backupValidateSubscriptions,
          validateMail: backupValidateMail,
          validateReviewHistory: backupValidateReviewHistory,
          stageMedia: async (rel, bytes) => {
            if (!inShell()) throw new Error("浏览器模式不支持恢复本地附件，请使用桌面工作台");
            return backupRestoreMedia(rel, bytes, dir);
          },
          updateMaterial: !inShell()
            ? (_binding, m) => restoreBrowserMaterial(m)
            : (binding, m) => backupRestoreMaterial(binding, m, dir),
          updateCard: !inShell()
            ? (_binding, c) => restoreBrowserCard(c)
            : (binding, c) => backupRestoreCard(binding, c, dir),
          saveArtifact: !inShell() ? restoreBrowserArtifact : (a) => backupRestoreArtifact(a, dir),
          saveSettings: (s) => storePreferences(s, apiKey, dir),
          restoreR4: (snapshot) => backupRestoreR4(snapshot, dir),
          restoreSubscriptions: async (snapshot) => {
            const written = await backupRestoreSubscriptions(snapshot, dir);
            const rows = await dbListSubscriptions(dir);
            setSubscriptions(rows.map((row) => ({ ...row, type: row.type as Subscription["type"] })));
            return written;
          },
          restoreMail: async (snapshot) => {
            const counts = await backupRestoreMail(snapshot, dir);
            window.dispatchEvent(new Event("knowflick:mail-accounts-changed"));
            return counts;
          },
          restoreReviewHistory: (snapshot) => backupRestoreReviewHistory(snapshot, dir),
          readExistingSearchHistory: async () => {
            if (inShell()) return (await loadStore(dir)).searchHistory;
            return localStorage.getItem(SEARCH_HISTORY_STORAGE_KEY);
          },
          persistSearchHistory,
          replaceSearchHistory: (history) => searchHistoryState.replace(history),
          restoreDeletedRecords: (snapshot) => backupRestoreDeletedRecords(snapshot, dir),
          restoreSnapshots: (snapshot) => backupRestoreSnapshots(snapshot, dir),
          restoreOcrCorrections: (snapshot) => backupRestoreOcrCorrections(snapshot, dir),
          restoreProperties: (snapshot) => backupRestoreProperties(snapshot, dir),
          restoreNoteMeta: (snapshot) => backupRestoreNoteMeta(snapshot, dir),
          restoreNote: (binding, note) => backupRestoreNote(binding, note, dir),
          restoreNoteHistory: (binding, note, revisions) => backupRestoreNoteHistory(binding, note, revisions, dir),
          refreshArtifacts: async () => {
            setArtifacts((await readArtifacts(dir)).filter((item) => !item.isDeleted));
          },
          reloadSettings: async () => {
            const next = await readWorkspace();
            setFile(next.file);
            setApiKey(next.apiKey);
          },
          reloadWorkspace: () => load(true),
          onMarkWritesStarted: () => {
            writesStarted = true;
          },
        }),
      );
    } catch (e) {
      setError(`备份恢复失败：${String(e)}（${writesStarted ? "部分内容可能已写入，请检查本地数据" : "尚未写入任何内容"}）`);
    }
  };

  const openCard = (id: string) => {
    navigate("library");
    setSelectedId(id);
    setSource("card");
  };

  useWorkspaceBackgroundSync({
    inShell,
    dir,
    cards,
    notes: notesState.notes,
    providerId: file.settings.providerId,
    baseURL: file.settings.baseURL,
    apiKey,
    page,
    loading,
    busy,
    importRef,
    dbLibrarySignature,
    mailSyncDueAccounts,
    onCloseNavigation: closeNavigation,
    onOpenCapture: () => setCapture(true),
    onSetPage: setPage,
    onFocusSearch: focusSearch,
    onToggleNavigation: toggleNavigation,
    onExportBackup: () => exportBackup(false),
    onSetError: setError,
    onNavigate: navigate,
    onRestoreFromBackup: restoreFromBackup,
    onImportFiles: importFiles,
    menuDeps: layout,
  });

  /**
   * 打开某篇笔记（T13/G01：搜原文 → 打开笔记）。
   * 笔记页自己按 id 定位并载入——工作台不复制笔记内容，只传「要看哪一篇」。
   */
  const [openNoteId, setOpenNoteId] = useState<string | null>(null);
  const openNoteById = (id: string) => {
    setOpenNoteId(id);
    navigate("notes");
  };

  // 主动回顾计划（R4/D09）：存在 settings.json 的 raw.reviewSchedule。
  const reviewSchedule = useMemo(() => readReviewSchedule(file.raw), [file.raw]);
  const reviewFactsProjectStatus = reviewSchedule.projectScope.length === 0
    ? "ready"
    : projectIndexStatus !== "ready" ? projectIndexStatus
      : !notesLoaded ? "loading"
        : reviewSchedule.projectScope.every((id) => projectsState.some((project) => project.id === id)) ? "ready" : "unavailable";
  const reviewFactsProjectMembership = useMemo(() => {
    if (reviewSchedule.projectScope.length === 0 || reviewFactsProjectStatus !== "ready") return null;
    return projectFactMembership(reviewSchedule.projectScope, notesState.notes, cards, noteProjectIndex);
  }, [reviewSchedule.projectScope, reviewFactsProjectStatus, notesState.notes, cards, noteProjectIndex]);
  const updateReviewSchedule = useCallback(async (next: ReviewSchedule): Promise<boolean> => {
    const raw = writeReviewSchedule(file.raw, next);
    const updated = { ...file, raw };
    try {
      await storePreferences(updated, apiKey, dir);
      setFile(updated);
      return true;
    } catch (err) {
      setError(`保存回顾设置失败：${err instanceof Error ? err.message : String(err)}`);
      return false;
    }
  }, [file, apiKey, dir, setError]);

  const requestReviewNotificationPermission = async (): Promise<boolean> => {
    if (!inShell()) return false;
    const notifications = await import("../../shell/bridge/notifications");
    if (await notifications.isPermissionGranted()) return true;
    return (await notifications.requestPermission()) === "granted";
  };

  const activeProjectIds = useMemo(() => new Set(projectsState.map((project) => project.id)), [projectsState]);
  const { actionableReviewReminders } = useReviewNotifications({
    inShell,
    loading,
    notesLoaded,
    projectIndexStatus,
    goals: goalsState,
    notes: notesState.notes,
    noteKbIndex,
    materials,
    reviewSchedule,
    noteProjectIndex,
    activeProjectIds,
    updateReviewSchedule,
  });

  const theme = normalizePaperTheme(file.settings.paperTheme);
  const appearance = theme === "SYSTEM" ? systemAppearance : theme === "DARK" ? "dark" : "light";
  const navMode = layout.navMode;
  const pageTitle = isCollection ? tag || collectionNames[collection] : PAGE_TITLES[page];
  const navAction = layout.navShown ? "收起导航栏" : "展开导航栏";
  const listName = page === "notes" ? "笔记列表" : "内容列表";
  const listAction = `${layout.listShown ? "收起" : "展开"}${listName}`;
  // 快捷键提示来自 domain/shortcuts（与原生菜单同一份约定，见 P1-3）。
  const captureShortcut = shortcutHint("capture", navigator.platform);

  return (
    <div
      className="ws"
      ref={workspaceRef}
      data-appearance={appearance}
      data-nav={navMode}
      data-list={layout.listShown ? "expanded" : "collapsed"}
      data-has-list={isCollection || page === "notes" ? "" : undefined}
      data-compact={layout.compact ? "" : undefined}
      data-view={isCollection ? "collection" : "page"}
      data-workspace-root=""
      style={{
        ["--nav-w" as string]: `${layout.widths.nav}px`,
        ["--list-w" as string]: `${layout.widths.list}px`,
      }}
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes("Files")) e.preventDefault();
      }}
      onDrop={(e) => {
        e.preventDefault();
        if (!e.dataTransfer.files.length || busy || loading) return;
        const backups = Array.from(e.dataTransfer.files).filter(f => /\.kfbackup$/i.test(f.name));
        if (backups.length) {
          // 拖放的备份包走恢复而不是导入：同一份文件两个入口只会让人
          // 猜哪个对——恢复的失败提示也明确说「本地内容未受影响」。
          void restoreFromBackup(backups);
          return;
        }
        void importFiles(e.dataTransfer.files);
      }}
      // 原生拖放（macOS 的 NSDraggingDestination）走的是路径，不是 File 对象：
      // WebView 里拿不到真实路径，所以由原生侧读出内容再交给同一条导入流程。
      data-file-drop-target=""
    >
      <WorkspaceHeader
        compact={layout.compact}
        navToggleRef={navToggleRef}
        addRef={addRef}
        navAction={navAction}
        navShown={layout.navShown}
        listAction={listAction}
        listShown={layout.listShown}
        showListToggle={isCollection || page === "notes"}
        listControlsId={page === "notes" ? "notes-list" : "workspace-list"}
        showCrumb={(!isCollection && page !== "notes") || !layout.listShown}
        pageTitle={pageTitle}
        captureShortcut={captureShortcut}
        disabled={loading || busy}
        asrEnabled={asrEnabled}
        onToggleNavigation={toggleNavigation}
        onToggleList={layout.toggleList}
        onOpenCapture={() => { closeNavigation(); setCapture(true); }}
        onOpenInk={() => { closeNavigation(); setNotePad("ink"); }}
        onOpenVoice={() => { closeNavigation(); setNotePad("voice"); }}
        onTranscribe={() => { closeNavigation(); void transcribeAudio(); }}
        onPickNotesFile={() => { closeNavigation(); notesRef.current?.click(); }}
        onOpenFragment={() => { closeNavigation(); setFragmentCapture(true); }}
        onPickImportFile={() => { closeNavigation(); importRef.current?.click(); }}
        onNotice={(message) => setNotice(message)}
        onExportBackup={() => {
          void exportBackup(false).catch((err) => setError(`导出备份失败：${err instanceof Error ? err.message : String(err)}`));
        }}
      />

      <WorkspaceSidebar
        navRef={navRef}
        navToggleRef={navToggleRef}
        navMode={navMode}
        onCloseNavOverlay={() => layout.closeNavOverlay()}
        reviewEnabled={reviewEnabled}
        page={page}
        tag={tag}
        counts={{
          notes: notesState.notes.filter((n) => !n.isDeleted && n.archivedAt === null).length,
          inbox: counts.inbox,
          library: counts.library,
        }}
        navWidth={layout.widths.nav}
        onNavigate={(next) => navigate(next)}
        onStartResize={(e) => layout.startResize("nav", e)}
        onResetWidth={() => layout.resetWidth("nav")}
        onNudgeWidth={(delta) => layout.nudgeWidth("nav", delta)}
      />

      {layout.navMode === "overlay" ? (
        <button
          className="ws-nav-backdrop"
          aria-label="关闭导航栏"
          tabIndex={-1}
          onClick={closeNavigation}
        />
      ) : null}

      {!layout.compact ? (
        <button
          type="button"
          ref={navToggleRef}
          className="ws-edge-handle ws-edge-handle-nav"
          aria-label={navAction}
          title={navAction}
          aria-controls="workspace-nav"
          aria-expanded={layout.navShown}
          onClick={toggleNavigation}
        >
          <span className="ws-edge-pill" aria-hidden="true">
            <Icon name="chevron" size={12} />
          </span>
        </button>
      ) : null}

      {/*
        提示区做成**常驻**的 live region。

        为什么：屏幕阅读器只会播报「已经存在的 live region 里的内容变化」。
        原来提示条是条件渲染的（`notice ? <div role="status">… : null`），
        元素在出现的那一刻才插进 DOM——很多读屏软件这时还没挂上监听，
        提示就**静默地**出现了：视觉用户看得见，屏幕阅读器用户听不到。

        现在：容器一直在，消息节点也一直在（无消息时 `hidden`），
        文本变化会被 `aria-live="polite"` 捕获。
        `aria-atomic="true"` 让整条消息一起播报，而不是逐字读。
      */}
      <WorkspaceFeedbackHost
        notice={notice}
        stickyNotice={stickyNotice}
        error={error}
        errorIsReloadable={errorIsReloadable}
        busy={busy}
        onDismissNotice={() => setNotice("")}
        onCopyStickyNotice={() => {
          void navigator.clipboard?.writeText(stickyNotice).then(() => setNotice("已复制回执")).catch(() => setNotice("当前环境无法访问剪贴板"));
        }}
        onDismissStickyNotice={() => setStickyNotice("")}
        onReload={() => void load()}
        onDismissError={() => setError("")}
      />
      {isCollection ? (
        <>
          <section id="workspace-list" className="ws-list" data-workspace-pane="stream" aria-label="内容列表">
            <ListHeader
              title={tag || collectionNames[collection]}
              count={filtered.length}
              query={query}
              onQueryChange={setQuery}
              searchRef={searchRef}
              historyOpen={searchHistoryState.open}
              onHistoryOpenChange={searchHistoryState.setOpen}
              searchHistory={searchHistory}
              searchHint={shortcutHint("search", navigator.platform)}
              onRememberSearch={rememberSearch}
              onForgetSearch={forgetSearch}
              onClearSearchHistory={clearSearchHistory}
            />
            <ListFilterBar
              collection={collection}
              onSelectCollection={(next) => { setTag(""); navigate(next); }}
              favoritesCount={counts.favorites}
              archiveCount={counts.archive}
              tags={tags}
              tag={tag}
              onSelectTag={(nextTag) => {
                navigate("library");
                setTag(nextTag);
              }}
              source={source}
              onSourceChange={setSource}
              kbScope={kbScope}
              onKbScopeChange={setKbScope}
              knowledgeBases={notesState.knowledgeBases}
            />

            {batchCards.length > 0 || batchMaterials.length > 0 ? (
              <BatchBar
                batchCards={batchCards}
                batchMaterials={batchMaterials}
                batchCategory={batchCategory}
                loading={loading}
                busy={busy}
                onArchiveSelected={() => void archiveSelectedMaterials()}
                // 导出：复用整库导出的同一套生成逻辑，只把范围收窄到选中项
                // （文案里的条数与实际导出的数组同源，避免出现第二套导出格式）。
                onExportSelected={(count) => {
                  downloadMarkdownVault(batchMaterials, batchCards);
                  setNotice(`已导出 ${count} 条选中内容（Markdown）`);
                }}
                // 整段传进去：标签文案与 mutate 表达式（seenAt / favoritedAt / category）留在组件里。
                onRunOnSelectedCards={runOnSelectedCards}
                onSetCategory={setBatchCategory}
                onExitBatch={() => { setBatchIds(new Set()); setBatchCategory(null); }}
              />
            ) : null}

            {(page === "inbox" || page === "library") && lastImportReport ? (
              <details className="ws-import-report-strip nv-import-report">
                <summary>
                  上次导入报告（{lastImportReport.ok.length + lastImportReport.skipped.length + lastImportReport.failed.length}）
                </summary>
                {reportLines(lastImportReport).map((line, i) => (
                  <p key={i} className={`nv-report-line nv-report-${line.kind}`}>{line.text}</p>
                ))}
                <p className="ws-hint">{new Date(lastImportReport.at).toLocaleString("zh-CN")}</p>
              </details>
            ) : null}
            {page === "inbox" ? (
              <InboxFragmentsStrip dir={dir} onOpenFragments={() => navigate("fragments")} />
            ) : null}
            <EntryList
              loading={loading}
              entries={filtered}
              visibleCount={visibleCount}
              onLoadMore={() => setVisibleCount((n) => n + 60)}
              selectedId={selected?.id ?? ""}
              batchIds={batchIds}
              onBatchIdsChange={setBatchIds}
              onSelectId={setSelectedId}
              layout={layout}
              readerRef={readerRef}
              onOpenNote={openNoteById}
              query={query}
              tag={tag}
              source={source}
              collection={collection}
              onClearFilters={() => { setQuery(""); setTag(""); setSource("all"); }}
              attachmentHits={attachmentHits}
            />
            <div
              className="ws-resizer ws-resizer-list"
              role="separator"
              tabIndex={0}
              aria-orientation="vertical"
              aria-valuemin={240}
              aria-valuemax={480}
              aria-valuenow={layout.widths.list}
              onPointerDown={e => layout.startResize("list", e)}
              onDoubleClick={() => layout.resetWidth("list")}
              onKeyDown={e => {
                if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
                  e.preventDefault(); e.stopPropagation();
                  layout.nudgeWidth("list", e.key === "ArrowRight" ? 10 : -10);
                }
              }}
              title="双击恢复默认宽度"
              aria-label="拖拽调整列表宽度"
            />
          </section>

          {!layout.compact ? (
            <button
              type="button"
              className="ws-edge-handle ws-edge-handle-list"
              aria-label={listAction}
              title={listAction}
              aria-controls="workspace-list"
              aria-expanded={layout.listShown}
              onClick={layout.toggleList}
            >
              <span className="ws-edge-pill" aria-hidden="true">
                <Icon name="chevron" size={12} />
              </span>
            </button>
          ) : null}

          {selected && !loading ? (
            <EntryInspector
              key={`${selected.kind}:${selected.id}`}
              dir={dir}
              entry={selected}
              ocrEnabled={ocrEnabled}
              attachmentHits={attachmentHits.filter((hit) => hit.ownerKind !== "note" && hit.materialId === selected.id)}
              readerRef={readerRef}
              busy={busy}
              aiReady={aiReady}
              onSettings={() => navigate("settings")}
              onSave={(title, text, category, entryTags) =>
                saveEntry(selected, title, text, category, entryTags)
              }
              onConvert={() => convert(selected)}
              onEnsureNote={async () => {
                const current = selected;
                if (!current || current.kind !== "material") return;
                // current 已窄化为 RawMaterial（Entry 的 original 在 material 分支就是它）
                const material = current.original as RawMaterial;
                const outcome = await ensureNoteFromMaterial(
                  { id: material.id, title: material.title, rawText: material.rawText, cleanedMarkdown: material.cleanedMarkdown },
                  dir
                );
                await load(true);
                setNotice(`已转为可编辑笔记（${outcome.created ? "新建" : `已有 · 修订 ${outcome.revision}`}），在「笔记」里继续写。`);
              }}
              onAi={() => aiTransform(selected)}
              onFetch={() => fetchPage(selected)}
              onArchive={() =>
                act(async () => {
                  const m = selected.original as RawMaterial;
                  // 归档是「处理完了」，状态写 processed。
                  // 原先写的是 dismissed——而 dismissed 是用户**明确忽略**的语义，
                  // 来源洞察会据此给这个来源降权：用户只是归档了一份材料，
                  // 并不表示讨厌它的来源。而且提示写「已归档」、状态却是
                  // 「已忽略」，两处自相矛盾。
                  await updateMaterial({
                    ...m,
                    inboxStatus: m.inboxStatus === "inbox" ? "processed" : "inbox",
                    updatedAt: Date.now(),
                  });
                  setNotice(
                    m.inboxStatus === "inbox" ? "素材已归档，可在已归档中找回" : "已移回收件箱"
                  );
                })
              }
              onFavorite={() =>
                act(async () => {
                  const c = selected.original as KnowledgeCard;
                  await updateCard({
                    ...c,
                    isFavorite: !c.isFavorite,
                    favoritedAt: c.isFavorite ? null : Date.now(),
                  });
                })
              }
              onDelete={() =>
                act(async () => {
                  // 卡片删除是硬删除：素材保留，从素材转出的关系由 materialId 记录，
                  // 所以删卡不会丢原始记录。
                  const card = selected.original as KnowledgeCard;
                  const next = cards.filter((item) => item.id !== card.id);
                  await storeCardList(next, dir);
                  setCards(next);
                  setSelectedId("");
                  setNotice(`已删除知识卡「${card.headline}」。素材与归档内容不受影响。`);
                })
              }
            />
          ) : (
            <ReaderEmpty
              hasEntries={filtered.length > 0}
              query={query}
              tag={tag}
              onClearFilters={() => { setQuery(""); setTag(""); }}
              onNavigate={(target) => navigate(target)}
            />
          )}
        </>
      ) : (
        <>
          <main key={page} className="ws-reader ws-page" aria-label={pageTitle}>
            {APPS_SUBPAGES.includes(page) ? (
              <div className="ws-subpage-back">
                <button type="button" className="ws-subpage-back-btn" onClick={() => navigate("apps")}>
                  <Icon name="back" size={14} />
                  <span>返回应用</span>
                </button>
              </div>
            ) : page === "fragments" ? (
              <div className="ws-subpage-back">
                <button
                  type="button"
                  className="ws-subpage-back-btn"
                  onClick={() => navigate(fragmentsFrom)}
                >
                  <Icon name="back" size={14} />
                  <span>{fragmentsFrom === "apps" ? "返回应用" : "返回收件箱"}</span>
                </button>
              </div>
            ) : null}
            <Suspense fallback={<p className="ws-reader-scroll">正在加载…</p>}>
              {page === "apps" ? (
                <AppsHubView
                  mailInboxCount={materials.filter((m) => m.sourceType === "email" && m.inboxStatus === "inbox").length}
                  subscriptionsCount={subscriptions.length}
                  reviewEnabled={reviewEnabled}
                  onNavigate={(next) => navigate(next)}
                />
              ) : null}
              {page === "settings" ? (
                <SettingsPage
                  dir={dir}
                  file={file}
                  apiKey={apiKey}
                  reviewEnabled={reviewEnabled}
                  materials={materials}
                  cards={cards}
                  backupPassphrase={backupPassphrase}
                  mcpServerEnabled={mcpServerEnabled}
                  onBackupPassphraseChange={setBackupPassphrase}
                  onSave={async (next, key, enabled) => {
                    const updated = {
                      ...next,
                      raw: { ...next.raw, reviewPluginEnabled: enabled },
                    };
                    await storePreferences(updated, key, dir);
                    setFile(updated);
                    setApiKey(key);
                    setPersonalizationOn(personalizationEnabled(updated.raw));
                  }}
                  onBack={() => navigate("inbox")}
                  onPickRestoreFile={() => restoreRef.current?.click()}
                  onExportBackup={() => {
                    // 壳内导出走保存对话框（见 exportBackup）；浏览器体验模式跳过。
                    void exportBackup(true).catch((err) => setError(`导出备份失败：${err instanceof Error ? err.message : String(err)}`));
                  }}
                  onExportCardsJson={inShell() ? () => void exportCardsJsonForAndroid(dir) : undefined}
                  notify={{ notice: setNotice, error: setError }}
                />
              ) : null}
              {page === "stats" ? (
                <StatsView stats={stats} onBack={() => navigate("library")} />
              ) : null}
              {page === "artifacts" ? (
                <ArtifactsView
                  dir={dir}
                  cards={cards}
                  notes={notesState.notes.map((n) => ({ id: n.id, title: n.title }))}
                  onOpenCard={openCard}
                  onOpenNote={openNoteById}
                  onArtifactDeleted={(artifactId) => setArtifacts((current) => current.filter((item) => item.id !== artifactId))}
                  onBack={() => navigate("briefing")}
                />
              ) : null}
              {page === "notes" ? (
                <NotesView
                  dir={dir}
                  reloadToken={notesReloadToken}
                  ocrEnabled={ocrEnabled}
                  compact={layout.compact}
                  listShown={layout.listShown}
                  listAction={listAction}
                  onToggleList={layout.toggleList}
                  onAddAttachment={inShell() ? () =>
                    pickAttachmentMedia({ pickImageFile, readDroppedFile, saveMedia }, dir)
                  : undefined}
                  onOpenEditor={layout.showCompactReader}
                  attachableMedia={materials
                    .filter((m) => m.mediaPath)
                    .map((m) => ({ path: m.mediaPath as string, label: m.title }))}
                  onStateChange={updateNotesState}
                  openNoteId={openNoteId}
                  materials={materials}
                  onOpenMaterial={(id) => { navigate("library"); setKbScope(""); setSelectedId(id); setSource("material"); }}
                />
              ) : null}
              {page === "mail" ? (
                <MailboxView
                  dir={dir} materials={materials} settings={file.settings} apiKey={apiKey}
                  onRefresh={() => load(true)}
                  onSettings={() => navigate("settings")}
                  onOpenMaterial={(id) => { navigate("library"); setSelectedId(id); }}
                  digest={mailDigest}
                  onDigestChange={setMailDigest}
                  digestTitle={mailDigestTitle}
                  onDigestTitleChange={setMailDigestTitle}
                  insights={insights}
                  personalizationOn={personalizationOn}
                  onSaveDigest={(title, markdown, sources) =>
                    // 顺序与原实现一致：store → 置「已保存」→ 整表 reload。
                    saveMailDigest({ title, markdown, sources, dir }, {
                      storeMaterial,
                      markSaved: () => setMailDigest(current => current ? { ...current, saved: true } : null),
                      reload: () => load(true),
                    })
                  }
                />
              ) : null}
              {page === "subscriptions" ? (
                <SubscriptionsView
                  subscriptions={subscriptions}
                  busy={busy}
                  available={inShell()}
                  onAdd={addSubscription}
                  onToggle={toggleSubscription}
                  onDelete={removeSubscription}
                  onPoll={pollSubscription}
                />
              ) : null}
              {page === "briefing" ? (
                briefEnabled ? (
                  <Briefing cards={cards} onOpenCard={openCard} />
                ) : (
                  <ModuleDisabledNotice
                    module="认知简报"
                    hint="在设置 → 模块管理中重新启用「认知简报与知识周报」即可恢复。"
                    dataNote="已收集的素材与卡片不受影响。"
                  />
                )
              ) : null}
              {page === "review-facts" ? (
                <ReviewFactsView
                  dir={dir}
                  materials={materials}
                  cards={cards}
                  notes={notesLoaded ? notesState.notes : null}
                  goals={goalsState}
                  projects={projectsState}
                  projectIndexStatus={projectIndexStatus}
                  projectFactsStatus={reviewFactsProjectStatus}
                  projectNoteIds={reviewFactsProjectMembership?.noteIds ?? null}
                  projectMaterialIds={reviewFactsProjectMembership?.materialIds ?? null}
                  projectCardIds={reviewFactsProjectMembership?.cardIds ?? null}
                  schedule={reviewSchedule}
                  settings={file.settings}
                  apiKey={apiKey}
                  onScheduleChange={updateReviewSchedule}
                  reminders={actionableReviewReminders}
                  onEnableSystemNotifications={requestReviewNotificationPermission}
                  onOpenMaterial={(id) => { navigate("library"); setKbScope(""); setSelectedId(id); }}
                  onOpenCard={(id) => { setKbScope(""); openCard(id); }}
                  onOpenNote={openNoteById}
                />
              ) : null}
              {page === "profile" ? (
                <ProfileGovernanceView
                  dir={dir}
                  notes={notesState.notes}
                  notesStatus={notesReadStatus}
                  projects={projectsState}
                  noteProjectIndex={noteProjectIndex}
                  projectIndexStatus={projectIndexStatus}
                  settings={file.settings}
                  apiKey={apiKey}
                  onOpenNote={openNoteById}
                />
              ) : null}
              {page === "goals" ? <GoalsView dir={dir} materials={materials} notes={notesState.notes} onGoalsChange={setGoalsState} /> : null}
              {page === "projects" ? (
                <ProjectsView dir={dir} notes={notesState.notes.map((n) => ({ id: n.id, title: n.title }))} />
              ) : null}
              {page === "creative" ? (
                <CreativeView
                  dir={dir}
                  cards={cards}
                  notes={notesState.notes}
                  projects={projectsState}
                  projectsStatus={projectIndexStatus}
                  projectKnowledgeScopes={brainProjectKnowledgeScopes}
                  projectKnowledgeScopesStatus={brainProjectScopesStatus}
                  onArtifactSaved={(artifact) => setArtifacts((current) => [artifact, ...current.filter((item) => item.id !== artifact.id)])}
                />
              ) : null}
              {page === "brain" ? (
                <Assistant
                  dir={dir}
                  cards={cards}
                  artifacts={artifacts}
                  settings={file.settings}
                  apiKey={apiKey}
                  onOpenCard={openCard}
                  notes={notesState.notes.map((n) => ({ id: n.id, title: n.title }))}
                  projects={projectsState}
                  projectsStatus={projectIndexStatus}
                  projectKnowledgeScopes={brainProjectKnowledgeScopes}
                  projectKnowledgeScopesStatus={brainProjectScopesStatus}
                  onOpenNote={openNoteById}
                  onNavigateSettings={() => navigate("settings")}
                />
              ) : null}
              {page === "quiz" ? (
                <QuizPage
                  QuizComponent={Quiz}
                  cards={cards}
                />
              ) : null}
              {["feeds", "exam", "meeting", "media", "practice", "fragments"].includes(page) ? (
                <div className="ws-page-scroll">
                  {page === "feeds" ? <FeedsView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                  {page === "exam" ? <ExamPrepView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                  {page === "meeting" ? <MeetingView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                  {page === "media" ? <MediaStorageView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                  {page === "practice" ? <PracticeView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                  {page === "fragments" ? <FragmentsInboxView dir={dir} onNotice={setNotice} onError={setError} /> : null}
                </div>
              ) : null}
              {page === "review" && reviewEnabled ? (
                <div className="ws-review-page-scroll">
                  <ReviewOverviewPanel cards={cards} />
                  <Quiz
                    cards={cards}
                    algorithm="fsrs"
                    dueOnly
                    recordHistory={inShell()}
                    projectContext={reviewProjectContext}
                    onChange={persistReview}
                  />
                </div>
              ) : null}
            </Suspense>
          </main>
        </>
      )}

      <footer className="ws-status">
        <span>
          <Icon name="check" size={13} />
          {loading ? "正在读取…" : busy ? busyLabel : inShell() ? "已保存到本机" : "浏览器体验 · 内容存在本机"}
        </span>
      </footer>

      <input
        hidden
        ref={notesRef}
        type="file"
        multiple
        data-role="notes-to-cards"
        accept=".md,.markdown,.txt,.json"
        onChange={(e) => {
          if (e.target.files) void importNotesToCards(e.target.files);
          e.target.value = "";
        }}
      />

      <input
        hidden
        ref={importRef}
        type="file"
        multiple
        data-role="import-files"
        accept=".md,.markdown,.txt,.json,.docx,.pptx,.pdf,.eml,.png,.jpg,.jpeg,.webp,.gif,.heic"
        onChange={(e) => {
          if (e.target.files) void importFiles(e.target.files);
          e.target.value = "";
        }}
      />

      <input
        hidden
        ref={restoreRef}
        type="file"
        accept=".kfbackup,.zip,.json"
        aria-label="选择备份包"
        onChange={(e) => {
          if (e.target.files) void restoreFromBackup(e.target.files);
          e.target.value = "";
        }}
      />

      {capture ? (
        <CaptureDialog
          onClose={closeCapture}
          onSave={async (input) => {
            const m = makeMaterial(input);
            await updateMaterial(m);
            navigate("inbox");
            setSelectedId(m.id);
            setNotice("已存入收件箱");
          }}
        />
      ) : null}

      {fragmentCapture ? (
        <FragmentCaptureDialog
          onClose={() => setFragmentCapture(false)}
          onSave={async (input) => {
            if (!inShell()) throw new Error("碎片捕获需要桌面端运行");
            const result = await captureFragment(input, dir);
            setNotesReloadToken((value) => value + 1);
            openNoteById(result.noteId);
            setNotice(result.dedupeHit ? "相同链接已在笔记中，已合并保存意图" : "已保存为碎片，正在后台补全内容");
            return result;
          }}
        />
      ) : null}

      {notePad ? (
        <div
          className="ws-note-backdrop"
          role="dialog"
          aria-modal="true"
          aria-label={notePad === "ink" ? "手写笔记" : "语音笔记"}
          ref={notePadRef}
        >
          <div className="ws-note-panel">
            <header className="ws-note-head">
              <strong>{notePad === "ink" ? "手写笔记" : "语音笔记"}</strong>
              <button type="button" className="ws-icon-button" aria-label="关闭" onClick={() => setNotePad(null)}>
                <Icon name="close" size={14} />
              </button>
            </header>
            {notePad === "ink"
              ? <InkPad onCancel={() => setNotePad(null)} onSave={saveInkNote} />
              : <VoiceRecorder onCancel={() => setNotePad(null)} onSave={saveVoiceNote} />}
          </div>
        </div>
      ) : null}

      {preview.length > 0 ? (
        <AiPreviewDialog
          dialogRef={previewRef}
          preview={preview}
          selectedIds={previewSelectedIds}
          busy={busy}
          onToggleId={(id, checked) => {
            setPreviewSelectedIds((prev) => {
              const next = new Set(prev);
              if (checked) next.add(id);
              else next.delete(id);
              return next;
            });
          }}
          onToggleAll={() => {
            if (previewSelectedIds.size === preview.length) setPreviewSelectedIds(new Set());
            else setPreviewSelectedIds(new Set(preview.map((c) => c.id)));
          }}
          onCancel={() => setPreview([])}
          onConfirmSave={() => {
            void act(async () => {
              const toSave = preview.filter((c) => previewSelectedIds.has(c.id));
              for (const c of toSave) await updateCard(c);
              if (previewSource) {
                await updateMaterial({
                  ...previewSource,
                  inboxStatus: "processed",
                  updatedAt: Date.now(),
                });
              }
              setPreview([]);
              navigate("library");
              setSource("card");
              setNotice(`已存入 ${toSave.length} 张原子知识卡`);
            }).catch((e) => setError(userError(e)));
          }}
        />
      ) : null}
      <AppDialogHost />
    </div>
  );
}
