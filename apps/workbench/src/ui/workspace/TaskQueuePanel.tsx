/**
 * 后台任务看板（WP-02：失败记录 + 重试入口）。
 *
 * 后台任务（抓取/转写/摘要/导师等）失败到上限会进入 dead；此前用户只能看日志猜。
 * 这里列出各状态计数与失败清单，并给一条「重试」路径——重试会重新排队并清零失败计数。
 */
import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import {
  TASK_KINDS,
  TASK_STATE_LABELS,
  loadTaskQueueSummary,
  pauseTaskType,
  resumeTaskType,
  retryDeadTask,
  taskKindLabel,
  type TaskQueueSummaryInfo,
} from "../../domain/taskQueue";
import { userError } from "./userError";
import { BusyLabel } from "./BusyLabel";
import { Icon } from "./Icon";

interface Props {
  dir: string;
}

export function TaskQueuePanel({ dir }: Props) {
  const [summary, setSummary] = useState<TaskQueueSummaryInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [retrying, setRetrying] = useState<string | null>(null);
  const [pausingKind, setPausingKind] = useState<string | null>(null);
  const [message, setMessage] = useState("");
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop) return;
    setLoading(true);
    try {
      setSummary(await loadTaskQueueSummary(dir));
    } catch (error) {
      setMessage(`读取后台任务失败：${userError(error)}`);
    } finally {
      setLoading(false);
    }
  }, [desktop, dir]);

  useEffect(() => { void load(); }, [load]);

  const toggleKind = async (kind: string, paused: boolean) => {
    if (pausingKind) return;
    setPausingKind(kind);
    try {
      if (paused) {
        await resumeTaskType(kind, dir);
        setMessage(`${taskKindLabel(kind)}已恢复领取。`);
      } else {
        await pauseTaskType(kind, dir);
        setMessage(`${taskKindLabel(kind)}已暂停领取；正在跑的任务照常完成。`);
      }
      await load();
    } catch (error) {
      setMessage(`${paused ? "恢复" : "暂停"}失败：${userError(error)}`);
    } finally {
      setPausingKind(null);
    }
  };

  const retry = async (id: string) => {
    if (retrying) return;
    setRetrying(id);
    try {
      const changed = await retryDeadTask(id, dir);
      setMessage(changed ? "已重新排队，稍后刷新查看结果。" : "该任务已不在失败状态（可能已被处理）。");
      await load();
    } catch (error) {
      setMessage(`重试失败：${userError(error)}`);
    } finally {
      setRetrying(null);
    }
  };

  return (
    <section className="ws-settings-card" data-group="background" data-panel="task-queue">
      <div className="ws-settings-card-head">
        <Icon name="history" size={15} />
        <div>
          <h2>后台任务</h2>
          <p className="ws-hint">抓取、转写、纪要、摘要等后台任务的进度与失败重试</p>
        </div>
      </div>
      <div className="ws-settings-body">
        {!desktop ? (
          <p className="ws-hint" style={{ margin: 0 }}>后台任务只在桌面客户端运行；浏览器体验不跑队列。</p>
        ) : (
          <>
            <div className="ws-asr-actions">
              <button type="button" className="ws-bordered" data-action="refresh-task-queue" disabled={loading} onClick={() => { setMessage(""); void load(); }}>
                <BusyLabel busy={loading} idle="刷新任务状态" busyText="读取中…" />
              </button>
            </div>
            {summary ? (
              <div className="ws-hint" data-task-counts style={{ margin: 0 }}>
                {TASK_STATE_LABELS.map(([state, label]) => `${label} ${summary.counts[state] ?? 0}`).join(" · ")}
              </div>
            ) : null}
            {summary ? (
              <ul className="ws-subpanel-list" aria-label="按类型暂停后台任务">
                {TASK_KINDS.map((kind) => {
                  const paused = (summary.paused ?? []).includes(kind);
                  return (
                    <li key={kind} data-task-kind={kind} data-paused={paused ? "1" : "0"}>
                      <span className="ws-subpanel-main">
                        <span>{taskKindLabel(kind)}</span>
                        <span className="ws-subpanel-meta">{paused ? "已暂停领取" : "正常领取"}</span>
                      </span>
                      <span className="ws-subpanel-actions">
                        <button
                          type="button"
                          className="ws-bordered"
                          data-action={paused ? "resume-task-kind" : "pause-task-kind"}
                          disabled={pausingKind !== null}
                          onClick={() => void toggleKind(kind, paused)}
                        >
                          {pausingKind === kind ? "处理中…" : paused ? "恢复" : "暂停"}
                        </button>
                      </span>
                    </li>
                  );
                })}
              </ul>
            ) : null}
            {summary && summary.failures.length === 0 ? (
              <p className="ws-subpanel-empty">没有失败的后台任务。</p>
            ) : null}
            {summary && summary.failures.length > 0 ? (
              <ul className="ws-subpanel-list" aria-label="失败的后台任务">
                {summary.failures.map((job) => (
                  <li key={job.id} data-task-failure={job.id}>
                    <span className="ws-subpanel-main">
                      <span>{taskKindLabel(job.kind)}</span>
                      <span className="ws-subpanel-meta">{job.attempts}/{job.maxAttempts} 次 · {job.lastError || "未记录错误原因"}</span>
                    </span>
                    <span className="ws-subpanel-actions">
                      <button
                        type="button"
                        className="ws-bordered"
                        data-action="retry-task"
                        disabled={retrying !== null}
                        onClick={() => void retry(job.id)}
                      >
                        {retrying === job.id ? "重试中…" : "重试"}
                      </button>
                    </span>
                  </li>
                ))}
              </ul>
            ) : null}
          </>
        )}
        {message ? <p className="ws-hint" role="status" style={{ margin: 0 }}>{message}</p> : null}
      </div>
    </section>
  );
}
