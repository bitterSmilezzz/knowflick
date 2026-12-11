/**
 * 拖拽文件的去向判定（纯规则，便于单测）。
 *
 * 为什么单独抽出来：这条规则决定「拖进来的 .kfbackup」是**恢复备份**还是**当普通文件导入**。
 * 判错一次就会把备份包当成文本塞进笔记，用户的数据会被包文件污染而不自知。
 * 而它的调用点在 Workspace 的一个 useEffect 里，没有便宜的渲染测试能覆盖到。
 *
 * 规则与 Workspace.tsx 里的实现**逐字一致**：
 *   - 只要有一件是 .kfbackup，整批走恢复（而不是逐件分流）；
 *   - 扩展名不区分大小写（`.KFBACKUP` 也算）；
 *   - 其余一律走普通导入。
 */
export type DropTarget = "restore" | "import";

const BACKUP_SUFFIX = /\.kfbackup$/i;

export function isBackupFile(name: string): boolean {
  return BACKUP_SUFFIX.test(name);
}

/** 一批拖入文件的去向。空批次返回 null，调用方据此直接忽略。 */
export function dropTargetOf(names: readonly string[]): DropTarget | null {
  if (names.length === 0) return null;
  return names.some(isBackupFile) ? "restore" : "import";
}