/**
 * 宿主环境判定（批 2-C3 第一批）。
 *
 * 为什么单独一个文件：`inShell()` 回答的是「现在跑在桌面壳里还是浏览器里」，
 * 它是**平台事实**，不是数据访问。此前它混在 `shell/store.ts`（198 个导出的命令门面）里，
 * 导致 30 个纯界面组件为了问一句「是不是壳里」而 import 整个命令层——
 * 那层同时被 C3 的「界面只 import repository」边界盯着，于是这些组件永远赖在欠账名单上。
 *
 * 搬到独立模块后，这些组件的依赖从「命令门面」变成「平台判定」，边界立刻干净。
 * `shell/store.ts` **没有** re-export 本模块的 `inShell` —— 刻意不留旧出口：
 * 留一条就等于给「从命令门面问平台事实」留回流路，而守卫只能拦新增文件、拦不住有人图省事。
 * 搬迁已覆盖全部调用点（含 `main.tsx`、`crashReporter.ts`、`embeddingEngine.ts` 与相关用例）。
 */

/** 是否运行在桌面壳（Wails/Tauri 宿主）里。浏览器模式下为 false。 */
export function inShell(): boolean {
  return typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;
}

/**
 * 用系统默认浏览器打开外部链接。
 *
 * 这是**平台动作**而非数据访问：壳内交给宿主（`open_url` 会走系统浏览器），
 * 浏览器模式下退回 `window.open`。和 `inShell` 同属「平台事实/能力」这一类，
 * 所以一起留在这个模块，不放在命令门面里。
 */
export async function openExternalUrl(url: string): Promise<void> {
  if (inShell()) {
    const { invoke } = await import("./bridge/invoke");
    await invoke("open_url", { url });
    return;
  }
  window.open(url, "_blank", "noopener,noreferrer");
}
