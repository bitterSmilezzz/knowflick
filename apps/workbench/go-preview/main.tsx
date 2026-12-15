import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { setBridgeGeneration } from "../src/shell/bridge/invoke";
import { installFrontendCrashReporter } from "../src/shell/crashReporter";
import { CapsuleWindow } from "../src/ui/workspace/CapsuleWindow";
import { Workspace } from "../src/ui/workspace/Workspace";
import { WorkspaceBoundary } from "./WorkspaceBoundary";
import {
  CaptureCapsuleMaterial,
  ChooseLibrary,
  EnableEditing,
  GetShortcutStatus,
  HideCapsule,
  OpenInitialLibrary,
} from "./bindings/knowflick.local/workbench-go/previewservice";
import type { LibraryView, ShortcutStatus } from "./bindings/knowflick.local/workbench-go/models";

// 共享前端用 __TAURI_INTERNALS__ 判定是否运行在桌面壳；Wails 壳同为原生桌面。
if (!("__TAURI_INTERNALS__" in window)) {
  (window as unknown as { __TAURI_INTERNALS__: Record<string, unknown> }).__TAURI_INTERNALS__ = {};
}
// 崩溃取证：必须装在标记设置**之后**——上报器用 inShell() 判是否在桌面壳里，
// 标记没设好时装上去会静默不生效（打包后的 .app 里就永远抓不到前端异常）。
// 也必须装在 createRoot 之前，否则初始化阶段的异常抓不到。
installFrontendCrashReporter();

import "../src/ui/workspace/workspace.css";
import "./preview.css";

function currentLibrary(result: LibraryView | null) {
  if (!result) return;
  setBridgeGeneration(result.generation);
  (window as unknown as { __kfGeneration?: number }).__kfGeneration = result.generation;
  window.dispatchEvent(new CustomEvent("knowflick:library-changed"));
}

function WailsCapsule() {
  const [shortcut, setShortcut] = useState<string>();
  useEffect(() => {
    let active = true;
    void GetShortcutStatus().then((status: ShortcutStatus) => {
      if (active) setShortcut(status.registered ? status.shortcut : "全局快捷键未注册");
    }, () => {
      if (active) setShortcut("快捷键状态不可用");
    });
    return () => { active = false; };
  }, []);
  return <CapsuleWindow saveCapture={CaptureCapsuleMaterial} hide={HideCapsule} shortcut={shortcut} />;
}

function WorkbenchShell() {
  const [lib, setLib] = useState<LibraryView | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(true);

  useEffect(() => {
    let active = true;
    void OpenInitialLibrary()
      .then((result: LibraryView | null) => {
        if (!active) return;
        setLib(result);
        currentLibrary(result);
      })
      .catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : String(cause)); })
      .finally(() => { if (active) setBusy(false); });
    return () => { active = false; };
  }, []);

  // 原生事件（菜单 / 通知点击 / 拖放 / 后台库变更）转发到共享工作台监听的 DOM 事件。
  useEffect(() => {
    let disposed = false;
    let off: (() => void) | undefined;
    let offMenu: (() => void) | undefined;
    let offNotification: (() => void) | undefined;
    let offDrop: (() => void) | undefined;
    // @ts-expect-error: Wails 构建时注入的虚拟模块
    void import("/wails/runtime.js").then(runtime => {
      if (disposed) return;
      off = runtime.Events?.On?.("knowflick:library-changed", () => {
        window.dispatchEvent(new CustomEvent("knowflick:library-changed"));
      });
      offMenu = runtime.Events?.On?.("knowflick:menu", (event: { data?: unknown }) => {
        const action = typeof event?.data === "string" ? event.data : "";
        if (action) window.dispatchEvent(new CustomEvent("knowflick:menu", { detail: action }));
      });
      offNotification = runtime.Events?.On?.("knowflick:notification-action", (event: { data?: unknown }) => {
        const action = typeof event?.data === "string" ? event.data : "";
        if (action) window.dispatchEvent(new CustomEvent("knowflick:notification-action", { detail: action }));
      });
      offDrop = runtime.Events?.On?.("knowflick:dropped-files", (event: { data?: unknown }) => {
        const files = Array.isArray(event?.data) ? event.data : [];
        if (files.length) window.dispatchEvent(new CustomEvent("knowflick:dropped-files", { detail: files }));
      });
    }).catch(() => {});
    return () => { disposed = true; off?.(); offMenu?.(); offNotification?.(); offDrop?.(); };
  }, []);

  async function choose() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const result = await ChooseLibrary();
      if (result) { setLib(result); currentLibrary(result); }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  async function enableEditing() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const result = await EnableEditing();
      if (result) { setLib(result); currentLibrary(result); }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  // 应用内「关于」入口在设置页；原生菜单的「关于 KnowFlick」直接打开设置页的关于一节。
  useEffect(() => {
    const onAbout = () => window.dispatchEvent(new CustomEvent("knowflick:menu", { detail: "settings" }));
    window.addEventListener("knowflick:open-about", onAbout);
    return () => window.removeEventListener("knowflick:open-about", onAbout);
  }, []);

  return (
    <section className="preview-shared-shell" aria-label="KnowFlick">
      <div className="preview-shared-bar">
        <details className="preview-library">
          <summary>{lib ? lib.name + (lib.writable ? "" : "（只读）") : "未打开资料库"}</summary>
          <div className="preview-library-actions" onClick={(event) => {
            const trigger = event.target instanceof Element ? event.target.closest("button") : null;
            if (trigger && !trigger.disabled) {
              const disclosure = event.currentTarget.closest("details");
              if (disclosure) disclosure.open = false;
            }
          }}>
            <button type="button" disabled={busy} onClick={() => void choose()}>打开资料库</button>
            {lib && !lib.writable ? <button type="button" disabled={busy} onClick={() => void enableEditing()}>启用编辑</button> : null}
          </div>
        </details>
      </div>
      {error ? <p className="preview-error" role="alert" style={{ margin: "8px 12px" }}>{error}</p> : null}
      {lib ? <WorkspaceBoundary><Workspace key={lib.generation} /></WorkspaceBoundary> : <p className="preview-count" style={{ padding: 16 }}>{busy ? "正在打开资料库…" : "先打开一个资料库。"}</p>}
    </section>
  );
}

const root = document.getElementById("root");
const isCapsule = typeof window !== "undefined" && window.location.search.includes("window=capsule");
if (root) createRoot(root).render(isCapsule ? <WailsCapsule /> : <WorkbenchShell />);
