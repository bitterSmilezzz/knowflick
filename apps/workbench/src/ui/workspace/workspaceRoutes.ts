import type { Collection } from "./model";

export type WorkspacePage =
  | Collection
  | "settings"
  | "notes"
  | "apps"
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

export interface AppHubItem {
  page: WorkspacePage;
  icon: string;
  label: string;
  desc: string;
}

/** 应用中心四组核心能力（替代侧边栏两层折叠树）。 */
export const APP_NAV_GROUPS: ReadonlyArray<{
  label: string;
  items: ReadonlyArray<AppHubItem>;
}> = [
  {
    label: "学习",
    items: [
      { page: "brain", icon: "sparkles", label: "知识问答", desc: "基于已保存笔记与卡片问答并溯源出处。" },
      { page: "quiz", icon: "quiz", label: "知识测验", desc: "随时抽测知识卡，不影响长期复习排期。" },
      { page: "exam", icon: "exam", label: "备考计划", desc: "按考试目标拆解复习进度与待补项。" },
      { page: "practice", icon: "practice", label: "题库练习", desc: "刷题判分、整理错题本与模考复盘。" },
    ],
  },
  {
    label: "洞察",
    items: [
      { page: "briefing", icon: "brief", label: "认知简报", desc: "定期汇总新增内容、趋势与值得温故的旧卡。" },
      { page: "review-facts", icon: "history", label: "复盘", desc: "按事实回顾近期记录与未处理待办。" },
      { page: "stats", icon: "chart", label: "统计", desc: "查看卡片、素材、收藏与复习进度概览。" },
      { page: "feeds", icon: "rss", label: "信息流", desc: "浏览订阅更新并一键收藏为碎片。" },
    ],
  },
  {
    label: "记忆",
    items: [
      { page: "profile", icon: "profile", label: "我的记忆", desc: "管理个人偏好与对外可见范围。" },
      { page: "goals", icon: "goals", label: "目标", desc: "关联项目笔记与阶段目标进展。" },
      { page: "projects", icon: "projects", label: "项目记忆", desc: "为单个项目隔离专属资料与结论。" },
    ],
  },
  {
    label: "产出",
    items: [
      { page: "artifacts", icon: "layers", label: "产物库", desc: "集中查看创作与总结沉淀的结果。" },
      { page: "creative", icon: "creative", label: "创作台", desc: "结合指定知识范围起草与导出内容。" },
      { page: "meeting", icon: "meeting", label: "会议", desc: "转写会议录音、生成纪要并导出。" },
      { page: "media", icon: "media", label: "媒体存储", desc: "管理本地原件、缩略图与磁盘占用。" },
    ],
  },
];

/** 外部来源接入卡片（放在应用中心底部，侧栏不再单独占折叠组）。 */
export const SOURCE_HUB_ITEMS: ReadonlyArray<AppHubItem> = [
  { page: "mail", icon: "mail", label: "邮箱", desc: "同步、检索并 AI 归纳已导入邮件。" },
  { page: "subscriptions", icon: "rss", label: "订阅源", desc: "添加 RSS/Newsletter 并管理拉取频率。" },
  { page: "fragments", icon: "card", label: "碎片收件箱", desc: "批量整理浏览捕获与剪藏碎片。" },
];

export const APP_PAGES: ReadonlyArray<WorkspacePage> = APP_NAV_GROUPS.flatMap((group) =>
  group.items.map((item) => item.page),
);

/** 从应用中心进入、顶部需要显示「返回应用」的二级页面。 */
export const APPS_SUBPAGES: ReadonlyArray<WorkspacePage> = [
  ...APP_PAGES,
  "mail",
  "subscriptions",
];

export const PAGE_TITLES: Record<string, string> = {
  settings: "设置",
  apps: "应用",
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
