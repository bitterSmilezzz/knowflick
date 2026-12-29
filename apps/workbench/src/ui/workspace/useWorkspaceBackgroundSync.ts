import { useEffect, useRef, type RefObject } from "react";
import type { KnowledgeCard } from "../../domain/card";
import { EmbeddingEngine, syncCardEmbeddings, syncNoteChunkEmbeddings } from "../../domain/embeddingEngine";
import type { Note } from "../../domain/note";
import { dropTargetOf, isBackupFile } from "./dropTarget";
import { EXTERNAL_REFRESH_INTERVAL_MS, externalChangeDetected } from "./externalRefresh";
import { notificationActionToPage } from "./menuActions";
import type { WorkspacePage } from "./workspaceRoutes";

export interface DroppedFileLike {
  name: string;
  mime: string;
  text: string;
  dataB64?: string;
}

/**
 * 工作台后台同步与宿主事件监听：
 * - 轮询外部进程写入导致的库签名变化
 * - 卡片与笔记分片向量静默补索引
 * - 后台邮件定时同步
 * - 原生菜单、系统通知动作与 macOS 原生拖放事件
 */
export function useWorkspaceBackgroundSync(params: {
  inShell: () => boolean;
  dir: string;
  cards: KnowledgeCard[];
  notes: Note[];
  providerId: string;
  baseURL: string;
  apiKey: string;
  page: WorkspacePage;
  loading: boolean;
  busy: boolean;
  importRef: RefObject<HTMLInputElement | null>;
  dbLibrarySignature: (dir: string) => Promise<string>;
  mailSyncDueAccounts: (dir: string) => Promise<unknown[]>;
  onCloseNavigation: () => void;
  onOpenCapture: () => void;
  onSetPage: (page: WorkspacePage) => void;
  onFocusSearch: () => void;
  onToggleNavigation: () => void;
  onExportBackup: () => Promise<unknown>;
  onSetError: (message: string) => void;
  onNavigate: (page: WorkspacePage) => void;
  onRestoreFromBackup: (files: File[]) => Promise<void>;
  onImportFiles: (files: File[]) => Promise<void>;
  menuDeps: unknown;
}): void {
  const { inShell, dir, dbLibrarySignature, mailSyncDueAccounts } = params;
  const paramsRef = useRef(params);
  paramsRef.current = params;

  // 发现外部进程（如 MCP server）直接写 SQLite 导致的改动
  useEffect(() => {
    if (!inShell() || !dir) return;
    let cancelled = false;
    let last = "";
    const check = async () => {
      if (cancelled) return;
      try {
        const signature = await dbLibrarySignature(dir);
        if (cancelled) return;
        if (externalChangeDetected(last, signature)) {
          last = signature;
          window.dispatchEvent(new CustomEvent("knowflick:library-changed"));
        } else {
          last = signature;
        }
      } catch {
        // 库还没建出来（首次启动）——下次再试，不打扰用户。
      }
    };
    void check();
    const timer = window.setInterval(() => void check(), EXTERNAL_REFRESH_INTERVAL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [dir, inShell, dbLibrarySignature]);

  // 后台静默同步未生成向量的卡片至 SQLite 向量表（不阻塞界面）
  useEffect(() => {
    if (!params.cards.length) return;
    const engine = new EmbeddingEngine({
      providerId: params.providerId,
      baseURL: params.baseURL,
      apiKey: params.apiKey,
    });
    void syncCardEmbeddings(params.cards, engine, { dir: params.dir }).catch((err) => {
      console.warn("卡片向量同步非阻塞跳过:", err);
    });
  }, [params.cards, params.providerId, params.baseURL, params.apiKey, params.dir]);

  // 笔记独立补索引：无卡片的资料库也能召回笔记，旧资料库和模型的任务不会继续取下一批。
  useEffect(() => {
    if (!params.dir || !params.notes.some((note) => !note.isDeleted)) return;
    const task = new AbortController();
    const engine = new EmbeddingEngine({
      providerId: params.providerId,
      baseURL: params.baseURL,
      apiKey: params.apiKey,
    });
    void syncNoteChunkEmbeddings(engine, { dir: params.dir, signal: task.signal });
    return () => task.abort();
  }, [params.notes, params.providerId, params.baseURL, params.apiKey, params.dir]);

  // 后台邮件轮询（间隔与退避由 Go 侧决定）
  useEffect(() => {
    if (!inShell() || !dir) return;
    let cancelled = false;
    const tick = async () => {
      if (cancelled || document.hidden) return;
      try {
        const outcomes = await mailSyncDueAccounts(dir);
        if (!cancelled && outcomes.length) {
          window.dispatchEvent(new CustomEvent("knowflick:library-changed"));
        }
      } catch (err) {
        console.warn("邮件定时同步跳过:", err);
      }
    };
    const timer = window.setInterval(() => void tick(), 60_000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [dir, inShell, mailSyncDueAccounts]);

  // 桌面宿主将原生菜单与系统通知动作转为 DOM 事件
  useEffect(() => {
    const onMenu = (event: Event) => {
      const p = paramsRef.current;
      const id = (event as CustomEvent<string>).detail;
      if (id === "capture") {
        if (!p.loading && !p.busy) {
          p.onCloseNavigation();
          p.onOpenCapture();
        }
      } else if (id === "find") {
        if (!["inbox", "library", "favorites", "archive"].includes(p.page)) {
          p.onSetPage("library");
        }
        p.onFocusSearch();
      } else if (id === "toggle-nav") {
        p.onToggleNavigation();
      } else if (id === "import") {
        p.importRef.current?.click();
      } else if (id === "export") {
        void p
          .onExportBackup()
          .catch((err) => p.onSetError(`导出备份失败：${err instanceof Error ? err.message : String(err)}`));
      } else if (id === "settings") {
        p.onNavigate("settings");
      } else if (id === "quiz") {
        p.onNavigate("quiz");
      } else if (id === "privacy" || id === "licenses" || id === "about") {
        window.dispatchEvent(new CustomEvent("knowflick:open-about", { detail: id }));
      } else if (["inbox", "library", "favorites", "archive"].includes(id)) {
        p.onNavigate(id as WorkspacePage);
      }
    };
    const onNotification = (event: Event) => {
      const next = notificationActionToPage((event as CustomEvent<string>).detail);
      if (next) paramsRef.current.onNavigate(next as WorkspacePage);
    };
    window.addEventListener("knowflick:menu", onMenu);
    window.addEventListener("knowflick:notification-action", onNotification);
    return () => {
      window.removeEventListener("knowflick:menu", onMenu);
      window.removeEventListener("knowflick:notification-action", onNotification);
    };
  }, [params.page, params.loading, params.busy, params.menuDeps]);

  // 原生拖放（macOS）：Go 侧读出文件内容后转为 File，走同一条恢复/导入流程
  useEffect(() => {
    const onDropped = (event: Event) => {
      const p = paramsRef.current;
      const detail = (event as CustomEvent<DroppedFileLike[] | undefined>).detail;
      if (!detail?.length || p.busy || p.loading) return;
      const files = detail.map((item) => {
        const bytes = item.dataB64
          ? Uint8Array.from(atob(item.dataB64), (char) => char.charCodeAt(0))
          : new TextEncoder().encode(item.text);
        return new File([bytes], item.name, { type: item.mime });
      });
      if (dropTargetOf(files.map((file) => file.name)) === "restore") {
        void p.onRestoreFromBackup(files.filter((file) => isBackupFile(file.name)));
        return;
      }
      void p.onImportFiles(files);
    };
    window.addEventListener("knowflick:dropped-files", onDropped);
    return () => window.removeEventListener("knowflick:dropped-files", onDropped);
  }, [params.busy, params.loading]);
}
