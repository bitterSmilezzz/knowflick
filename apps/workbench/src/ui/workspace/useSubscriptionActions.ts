/**
 * 订阅四件事（批 2-C2 第三步）：添加 / 开关 / 删除 / 抓取一次。
 *
 * 为什么抽：这四条是**同一件事的四个动作**，但原来散在 Workspace.tsx 里
 * 一千四百多行附近，中间夹着手写笔记、语音导入、附件读取。
 * 抽出来的同时把两条容易踩错的约定写成类型签名的一部分：
 *  1. 订阅只存在桌面端的 SQLite 里 —— 浏览器体验下必须**明确报错**，不能静默失败；
 *  2. 删除是**硬删除、没有回收站** → 二次确认必须在调用方（订阅页）做，
 *     这个 hook 只负责「确认之后那一步」。
 *
 * 依赖通过参数注入（而不是 hook 自己 import store）：这样这个模块是纯逻辑，
 * 能用假 store 测，也避免界面层再多一个直接 import store 的地方。
 */
import { useCallback } from "react";
import {
  itemsToMaterials,
  parseSubscriptionPayload,
  requestUrlFor,
  type Subscription,
} from "../../domain/subscription";
import { makeMaterial } from "./model";

// —— 三条可独立测试的判定（拆分时锁行为，见同名 .test.ts）——
//
// 抽成纯函数而不是直接测 hook：本仓前端单测跑在 environment: node，
// 没有 React 渲染环境（也未引入 @testing-library/react）。
// 判定逻辑抽出来才能真正被断言，而不是靠「看着像对的」。

/** 浏览器体验下添加订阅是否必须拒绝（没有 SQLite 就没有持久化）。 */
export function shouldRejectAdd(inShell: boolean): boolean {
  return !inShell;
}

/** 浏览器体验下开关是否只改内存（不假装已持久化）。 */
export function shouldPersistToggle(inShell: boolean): boolean {
  return inShell;
}

/**
 * 删除只做「确认之后那一步」。
 *
 * 二次确认由订阅页的删除按钮负责；这里返回 true 表示**不需要**再确认一次。
 * 写成函数是为了让用例钉住这条，而不是只留在注释里。
 */
export function needsSecondConfirm(): boolean {
  return false;
}

export interface SubscriptionDeps {
  /** 当前资料库目录。 */
  dir: string;
  /** 手上已有的素材（抓取时按 sourceUrl 去重）。 */
  materials: readonly { sourceUrl?: string | null }[];
  /** 把一条素材落进收件箱（调用方负责更新界面状态）。 */
  storeMaterial: (material: ReturnType<typeof makeMaterial>) => Promise<void>;
  /** 长操作包装：设忙标签、失败统一报错。 */
  act: (action: () => Promise<void>) => Promise<void>;
  setBusyLabel: (label: string) => void;
  setNotice: (message: string) => void;
  /** 订阅列表状态更新（添加时前插、删改时按 id 替换/过滤）。 */
  setSubscriptions: (updater: (prev: Subscription[]) => Subscription[]) => void;
  saveSubscription: (sub: Subscription, dir: string) => Promise<void>;
  deleteSubscription: (id: string, dir: string) => Promise<void>;
  markPolled: (id: string, at: number, dir: string) => Promise<void>;
  fetchClip: (url: string) => Promise<{ text: string }>;
  inShell: () => boolean;
  now: () => number;
}

export function useSubscriptionActions(deps: SubscriptionDeps) {
  const {
    dir, materials, storeMaterial, act, setBusyLabel, setNotice, setSubscriptions,
    saveSubscription, deleteSubscription, markPolled, fetchClip, inShell, now,
  } = deps;

  const add = useCallback(
    async (sub: Subscription) => {
      // 浏览器体验没有 SQLite，静默失败会让用户以为加上了。
      if (!inShell()) throw new Error("订阅源保存在桌面端的 SQLite 里，请在桌面客户端添加");
      await saveSubscription(sub, dir);
      setSubscriptions((prev) => [sub, ...prev]);
      setNotice(`已添加订阅：${sub.title}`);
    },
    [dir, saveSubscription, setNotice, setSubscriptions, inShell],
  );

  const toggle = useCallback(
    async (sub: Subscription, active: boolean) => {
      const next = { ...sub, isActive: active };
      // 浏览器下只改内存：用户能继续看到这一条，但不会假装已持久化。
      if (inShell()) await saveSubscription(next, dir);
      setSubscriptions((prev) => prev.map((s) => (s.id === sub.id ? next : s)));
    },
    [dir, saveSubscription, setSubscriptions, inShell],
  );

  const remove = useCallback(
    async (sub: Subscription) => {
      // 硬删除、没有回收站：二次确认由订阅页的删除按钮负责，
      // 这里是被确认之后才走到的一步。改这里就别再加一次确认——会变成确认两次。
      if (inShell()) await deleteSubscription(sub.id, dir);
      setSubscriptions((prev) => prev.filter((s) => s.id !== sub.id));
      setNotice(`已删除订阅：${sub.title}`);
    },
    [dir, deleteSubscription, setNotice, setSubscriptions, inShell],
  );

  /**
   * 抓一次订阅。新条目按 sourceUrl 去重后进收件箱素材层，**不直接生成卡片**——
   * 提炼仍然由用户/模型决定。
   */
  const poll = useCallback(
    async (sub: Subscription) => {
      await act(async () => {
        if (!inShell()) throw new Error("浏览器无法跨站抓取，订阅抓取请在桌面客户端进行");
        setBusyLabel(`正在抓取「${sub.title}」…`);
        const url = requestUrlFor(sub);
        const response = await fetchClip(url);
        const items = parseSubscriptionPayload(sub, response.text);
        if (items.length === 0) {
          throw new Error("这次没有解析出条目，检查订阅地址是否为有效的 feed / GitHub 仓库");
        }
        const { materials: incoming, skipped } = itemsToMaterials(
          items,
          materials.map((m) => m.sourceUrl || ""),
          sub,
        );
        for (const entry of incoming) {
          await storeMaterial({
            ...makeMaterial({ title: entry.title, text: entry.text, url: entry.url }),
            metadataJson: entry.metadataJson,
          } as ReturnType<typeof makeMaterial>);
        }
        const polledAt = now();
        await markPolled(sub.id, polledAt, dir);
        setSubscriptions((prev) =>
          prev.map((s) => (s.id === sub.id ? { ...s, lastPolledAt: polledAt } : s)),
        );
        setNotice(
          `「${sub.title}」抓取完成：新增 ${incoming.length} 条素材` +
            (skipped > 0 ? `，${skipped} 条已存在或无链接` : ""),
        );
      });
    },
    [act, dir, fetchClip, markPolled, materials, now, setBusyLabel, setNotice, setSubscriptions, storeMaterial, inShell],
  );

  return { add, toggle, remove, poll };
}
