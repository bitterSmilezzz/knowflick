/**
 * 素材的网页快照（P1-2）。
 *
 * 快照是**用户数据**，不是可重建缓存：原页改版或 404 之后，它是唯一还能证明
 * 「当时写了什么」的东西。所以这里只读展示，删除要用户逐条确认，且不提供批量清理。
 *
 * 只存正文文字与提取文本，不存图片/CSS/脚本——界面必须说清这一点，
 * 免得用户以为离线打开能看到原排版。
 */
import { useCallback, useEffect, useState } from "react";
import {listSnapshots, readSnapshot, type SnapshotBody, type SnapshotEntry} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { latestSnapshotOf, snapshotAbsenceReason } from "../../domain/snapshot";
import { userError } from "./userError";

interface Props {
  materialId: string;
  /** 有 URL 的素材才谈得上「当时的网页」。 */
  sourceUrl: string | null;
}

export function SnapshotPanel({ materialId, sourceUrl }: Props) {
  const [info, setInfo] = useState<SnapshotEntry | null>(null);
  const [body, setBody] = useState<SnapshotBody | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop) { setLoading(false); return; }
    setLoading(true);
    setError("");
    try {
      const usage = await listSnapshots();
      const mine = latestSnapshotOf(
        usage.materials.filter((item) => item.materialId === materialId).flatMap((item) => item.snapshots),
        materialId,
      );
      setInfo(mine);
      setBody(mine ? await readSnapshot(materialId, mine.capturedAt) : null);
    } catch (cause) {
      setError(userError(cause));
    } finally {
      setLoading(false);
    }
  }, [desktop, materialId]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) return null;
  if (loading) return <p className="ws-hint">正在读取网页快照…</p>;
  if (error) return <p className="ws-hint" role="status">读取快照失败：{error}</p>;
  if (!info) {
    // 无来源网址的本地素材（手写/语音/图片/手记）不显示网页快照占位说明。
    if (!sourceUrl) return null;
    return <p className="ws-hint">{snapshotAbsenceReason(sourceUrl)}</p>;
  }

  return (
    <div className="ws-snapshot" data-section="snapshot">
      <p className="ws-hint" role="status">
        快照时间：{new Date(info.capturedAt).toLocaleString("zh-CN")}（{(info.bytes / 1024).toFixed(1)} KB）
        ·只保留当时的正文文字，不含图片与排版
      </p>
      {info.missing ? (
        <p className="ws-hint" role="status">这条快照的正文文件已不在（可能被外部删除），只剩清单记录。</p>) : null}
      {body?.text ? (
        <div className="ws-snapshot-text" aria-label="快照正文">{body.text}</div>
      ) : (
        <p className="ws-hint">快照里没有可读文字（当时正文抽取失败）。</p>
      )}
    </div>
  );
}
