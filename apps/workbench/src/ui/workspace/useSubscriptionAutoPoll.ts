import { useEffect, useRef } from "react";
import { isDue, type Subscription } from "../../domain/subscription";

export interface SubscriptionRowLike {
  id: string;
  type: string;
  title: string;
  targetUrl: string;
  intervalMinutes: number;
  lastPolledAt: number | null;
  isActive: boolean;
  createdAt: number;
}

/**
 * 桌面端订阅源加载与单并发自动轮询（浏览器模式无 SQLite 表，保持为空）。
 */
export function useSubscriptionAutoPoll(params: {
  dir: string;
  busy: boolean;
  inShell: () => boolean;
  subscriptions: Subscription[];
  listSubscriptions: (dir: string) => Promise<SubscriptionRowLike[]>;
  setSubscriptions: (rows: Subscription[]) => void;
  pollSubscription: (sub: Subscription) => Promise<void>;
  setNotice: (message: string) => void;
}): void {
  const { dir, busy, inShell, subscriptions, listSubscriptions, setSubscriptions } = params;
  const autoPollLock = useRef(false);
  const pollRef = useRef(params.pollSubscription);
  pollRef.current = params.pollSubscription;
  const notifyRef = useRef(params.setNotice);
  notifyRef.current = params.setNotice;

  useEffect(() => {
    if (!inShell()) return;
    let disposed = false;

    const tick = async () => {
      if (disposed || autoPollLock.current || busy) return;
      const due = subscriptions.filter((s) => isDue(s));
      if (due.length === 0) return;

      autoPollLock.current = true;
      const sub = due[0];
      try {
        await pollRef.current(sub);
      } catch (err) {
        notifyRef.current(`「${sub.title}」自动抓取失败：${err instanceof Error ? err.message : String(err)}`);
      } finally {
        autoPollLock.current = false;
      }
    };

    void tick();
    const timer = window.setInterval(() => void tick(), 60_000);
    return () => {
      disposed = true;
      window.clearInterval(timer);
    };
  }, [subscriptions, busy, inShell]);

  useEffect(() => {
    if (!inShell()) return;
    void listSubscriptions(dir)
      .then((rows) => {
        setSubscriptions(
          rows.map((r) => ({
            id: r.id,
            type: r.type as Subscription["type"],
            title: r.title,
            targetUrl: r.targetUrl,
            intervalMinutes: r.intervalMinutes,
            lastPolledAt: r.lastPolledAt,
            isActive: r.isActive,
            createdAt: r.createdAt,
          })),
        );
      })
      .catch((err) => console.warn("读取订阅源失败:", err));
  }, [dir, inShell, listSubscriptions, setSubscriptions]);
}
