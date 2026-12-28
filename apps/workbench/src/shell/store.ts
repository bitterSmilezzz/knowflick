/**
 * 命令级桥接门面 barrel（批次 2 拆分）。
 *
 * 按业务域拆到 `./store/` 下 7 个子模块，此处统一 re-export 以保持既有 90+ 调用方零改动。
 * 注意：平台判定 `inShell` / `openExternalUrl` 已迁至 `./platform`，刻意不在此处 re-export
 * （由 `tools/check_data_entry.py` 守卫）。
 */
export * from "./store/core";
export * from "./store/library";
export * from "./store/notes";
export * from "./store/backup";
export * from "./store/sync";
export * from "./store/media";
export * from "./store/scenes";
