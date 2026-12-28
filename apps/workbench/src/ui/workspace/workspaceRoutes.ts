import type { Collection } from "./model";

export type WorkspacePage =
  | Collection
  | "settings"
  | "notes"
  | "briefing"
  | "review-facts"
  | "profile"
  | "goals"
  | "projects"
  | "creative"
  | "brain"
  | "review"
  | "quiz"
  | "subscriptions"
  | "mail"
  | "artifacts"
  | "stats"
  | "feeds"
  | "exam"
  | "meeting"
  | "media"
  | "practice"
  | "fragments";

/** 应用段的第一层（2026-12-16 第一层减法）：10 个功能收进四组，组内才是具体页面。 */
export const APP_NAV_GROUPS: ReadonlyArray<{
  label: string;
  items: ReadonlyArray<{ page: WorkspacePage; icon: string; label: string }>;
}> = [
  {
    label: "学习",
    items: [
      { page: "brain", icon: "sparkles", label: "知识问答" },
      { page: "quiz", icon: "quiz", label: "知识测验" },
      { page: "exam", icon: "exam", label: "备考计划" },
      { page: "practice", icon: "practice", label: "题库练习" },
    ],
  },
  {
    label: "洞察",
    items: [
      { page: "briefing", icon: "brief", label: "认知简报" },
      { page: "review-facts", icon: "history", label: "复盘" },
      { page: "stats", icon: "chart", label: "统计" },
      { page: "feeds", icon: "rss", label: "信息流" },
    ],
  },
  {
    label: "记忆",
    items: [
      { page: "profile", icon: "profile", label: "我的记忆" },
      { page: "goals", icon: "goals", label: "目标" },
      { page: "projects", icon: "projects", label: "项目记忆" },
    ],
  },
  {
    label: "产出",
    items: [
      { page: "artifacts", icon: "layers", label: "产物库" },
      { page: "creative", icon: "creative", label: "创作台" },
      { page: "meeting", icon: "meeting", label: "会议" },
      { page: "media", icon: "media", label: "媒体存储" },
    ],
  },
];

export const APP_PAGES: ReadonlyArray<WorkspacePage> = APP_NAV_GROUPS.flatMap((group) =>
  group.items.map((item) => item.page),
);

export const PAGE_TITLES: Record<string, string> = {
  settings: "设置",
  "review-facts": "复盘",
  profile: "我的记忆",
  goals: "目标",
  projects: "项目记忆",
  creative: "创作台",
  notes: "笔记",
  briefing: "认知简报",
  brain: "知识问答",
  review: "温故复习",
  subscriptions: "订阅源",
  mail: "邮箱",
  feeds: "信息流",
  exam: "备考计划",
  meeting: "会议",
  media: "媒体存储",
  practice: "题库练习",
  fragments: "碎片收件箱",
};
