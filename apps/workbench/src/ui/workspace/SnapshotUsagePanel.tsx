/**
 * 设置 → 存储：网页快照占用与按来源删除（P1-2.4）。
 *
 * 快照是**用户数据**，不是可重建缓存：这里只做用户对单条快照的显式确认删除，
 * 不做批量自动清理，也不把它混进「清理缓存」那类入口。
 * 删除前必须说清「释放多少、不影响正文」。
 */
import { useCallback, useEffect, useState } from "react";
import {deleteSnapshot, listSnapshots, readSnapshot, type SnapshotUsage} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { useDeleteConfirm } from "./useDeleteConfirm";
import { snapshotDeleteLabel } from "../../domain/snapshot";
import { userError } from "./userError";

export function SnapshotUsagePanel() {
  const [usage, setUsage] = useState<SnapshotUsage | null>(null);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const desktop = inShell();
  // 快照是用户数据：删除必须二次确认（与删除订阅、删除卡片同一套状态机）。
  const confirm = useDeleteConfirm((target) => { void remove(target); });

  const load = useCallback(async () => {
    if (!desktop) return;
    try { setUsage(await listSnapshots()); }
    catch (error) { setMessage(`读取快照占用失败：${userError(error)}`); }
  }, [desktop]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) {
    return <p className="ws-hint">网页快照只在桌面客户端保存；浏览器体验不抓取网页原文。</p>;
  }
  if (!usage) return <p className="ws-hint">正在读取快照占用…</p>;

  const remove = async (target: string) => {
    const [materialId, capturedAtText] = target.split(":");
    const capturedAt = Number(capturedAtText);
    setBusy(target);
    setMessage("");
    try {
      // 正文文件可能已经不在了（清单里会标出来）：那种条目只有行没有字节，
      // 先读一次会直接报错、把「删掉这条幽灵记录」也堵死。所以只在正文还在时才预读。
      const snapshot = usage.materials
        .filter((entry) => entry.materialId === materialId)
        .flatMap((entry) => entry.snapshots)
        .find((item) => item.capturedAt === capturedAt);
      if (!snapshot?.missing) await readSnapshot(materialId, capturedAt);
      const result = await deleteSnapshot(materialId, capturedAt);
      setMessage(snapshot?.missing
        ? `已删除这条快照的记录；它的正文文件本来就不在，没有占用可释放。笔记正文与来源链接不受影响。`
        : `已删除这条快照，释放 ${(result.freedBytes / 1024).toFixed(1)} KB；笔记正文与来源链接不受影响。`);
      await load();
    } catch (error) {
      setMessage(`删除快照失败：${userError(error)}`);
    } finally {
      setBusy("");
    }
  };

  return (
    <div className="ws-subpanel-body" data-section="snapshot-usage">
      <p className="ws-subpanel-note">
        共 {usage.totalCount} 条，占用 {(usage.totalBytes / 1024 / 1024).toFixed(2)} MB。
        快照属用户数据，不随缓存清理自动删除。
      </p>
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
      {usage.materials.length === 0 ? (
        <p className="ws-subpanel-empty">还没有网页快照。在素材详情点「抓取正文」后会保存一份。</p>
      ) : (
        <ul className="ws-subpanel-list" aria-label="快照来源清单">
          {usage.materials.map((entry) => (
            <li key={entry.materialId}>
              <span className="ws-subpanel-main">
                <span>{entry.title}</span>
                <span className="ws-subpanel-meta">
                  {entry.materialInTrash ? "回收站 · " : ""}{entry.snapshots.length} 条 · {(entry.bytes / 1024).toFixed(1)} KB
                </span>
              </span>
              <span className="ws-subpanel-actions">
                {entry.snapshots.map((snapshot) => (
                  <button key={snapshot.capturedAt} type="button" className="ws-md-note-link"
                    aria-pressed={confirm.isArmed(`${entry.materialId}:${snapshot.capturedAt}`)}
                    disabled={busy === `${entry.materialId}:${snapshot.capturedAt}`}
                    onClick={() => confirm.request(`${entry.materialId}:${snapshot.capturedAt}`)}>
                    {snapshotDeleteLabel(snapshot, confirm.isArmed(`${entry.materialId}:${snapshot.capturedAt}`))}
                    {snapshot.missing ? "（文件缺失）" : ""}
                  </button>
                ))}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
