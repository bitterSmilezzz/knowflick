import { createRef } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AppsHubView } from "./AppsHubView";
import { ListFilterBar } from "./ListFilterBar";
import { WorkspaceHeader } from "./WorkspaceChrome";
import { WorkspaceSidebar } from "./WorkspaceSidebar";

describe("应用中心卡片墙", () => {
  it("渲染四个能力组、外部来源与可选计数", () => {
    const html = renderToStaticMarkup(
      <AppsHubView
        mailInboxCount={3}
        subscriptionsCount={2}
        reviewEnabled={false}
        onNavigate={() => {}}
      />,
    );
    expect(html).toContain('data-page="apps"');
    expect(html).toContain("学习");
    expect(html).toContain("洞察");
    expect(html).toContain("记忆");
    expect(html).toContain("产出");
    expect(html).toContain("外部来源");
    expect(html).toContain("知识问答");
    expect(html).toContain("知识测验");
    expect(html).toContain("认知简报");
    expect(html).toContain("统计");
    expect(html).toContain("产物库");
    expect(html).toContain("邮箱");
    expect(html).toContain("订阅源");
    expect(html).toContain("碎片收件箱");
    expect(html).toContain(">3<");
    expect(html).toContain(">2<");
    expect(html).not.toContain("温故复习");
  });

  it("启用复习插件时显示置顶温故复习卡片", () => {
    const html = renderToStaticMarkup(
      <AppsHubView
        mailInboxCount={0}
        subscriptionsCount={0}
        reviewEnabled
        onNavigate={() => {}}
      />,
    );
    expect(html).toContain("温故复习");
    expect(html).not.toContain("ws-app-card-count");
  });
});

describe("极简侧边栏", () => {
  const baseProps = {
    navRef: createRef<HTMLElement>(),
    navToggleRef: createRef<HTMLButtonElement>(),
    navMode: "fixed",
    onCloseNavOverlay: () => {},
    page: "inbox" as const,
    tag: "",
    counts: { notes: 4, inbox: 2, library: 6 },
    navWidth: 200,
    onNavigate: () => {},
    onStartResize: () => {},
    onResetWidth: () => {},
    onNudgeWidth: () => {},
  };

  it("只渲染 4 个扁平入口与底部设置，零折叠三角与组标题", () => {
    const html = renderToStaticMarkup(<WorkspaceSidebar {...baseProps} reviewEnabled={false} />);
    expect(html).toContain("收件箱");
    expect(html).toContain("笔记");
    expect(html).toContain("知识库");
    expect(html).toContain("应用");
    expect(html).toContain("设置");
    expect(html).not.toContain("<details");
    expect(html).not.toContain("ws-group-label");
    expect(html).not.toContain("温故复习");
    expect(html).not.toContain('aria-label="收起导航栏"');
    expect(html).not.toContain("ws-nav-collapse");
  });

  it("启用复习插件且处于应用子页时高亮正确", () => {
    const html = renderToStaticMarkup(
      <WorkspaceSidebar {...baseProps} page="mail" reviewEnabled />,
    );
    expect(html).toContain("温故复习");
    expect(html).toMatch(/aria-current="page"[^>]*>.*应用/s);
  });
});

describe("知识库列表内范围筛选", () => {
  it("收件箱模式下不显示收藏/已归档范围切换", () => {
    const html = renderToStaticMarkup(
      <ListFilterBar
        collection="inbox"
        onSelectCollection={() => {}}
        source="all"
        onSourceChange={() => {}}
        kbScope=""
        onKbScopeChange={() => {}}
        knowledgeBases={[]}
      />,
    );
    expect(html).not.toContain("ws-collection-tabs");
    expect(html).toContain("ws-filter-tabs");
    expect(html).toContain('aria-label="筛选"');
    expect(html).toContain('aria-expanded="false"');
    expect(html).toMatch(/role="dialog"[^>]*hidden/);
  });

  it("知识库模式下展示全部内容/收藏/已归档与分类下拉", () => {
    const html = renderToStaticMarkup(
      <ListFilterBar
        collection="favorites"
        onSelectCollection={() => {}}
        favoritesCount={5}
        archiveCount={2}
        tags={["AI", "工程"]}
        tag="AI"
        onSelectTag={() => {}}
        source="all"
        onSourceChange={() => {}}
        kbScope=""
        onKbScopeChange={() => {}}
        knowledgeBases={[{ id: "kb1", name: "工作库", description: "", createdAt: 1, updatedAt: 1 }]}
      />,
    );
    expect(html).toContain("已启用 2 项");
    expect(html).toContain("重置");
    expect(html).toContain("全部内容");
    expect(html).toContain("收藏");
    expect(html).toContain("已归档");
    expect(html).toContain("按分类筛选");
    expect(html).toContain("工作库");
  });
});

describe("顶栏拆分记录按钮", () => {
  it("桌面宽窗顶栏不显示任何面板开关，仅在紧凑模式下渲染", () => {
    const html = renderToStaticMarkup(
      <WorkspaceHeader
        compact={false}
        navToggleRef={createRef<HTMLButtonElement>()}
        addRef={createRef<HTMLButtonElement>()}
        navAction="收起导航栏"
        navShown
        listAction="收起内容列表"
        listShown
        showListToggle
        listControlsId="workspace-list"
        showCrumb
        pageTitle="收件箱"
        captureShortcut="⌘N"
        disabled={false}
        asrEnabled={false}
        onToggleNavigation={() => {}}
        onToggleList={() => {}}
        onOpenCapture={() => {}}
        onOpenInk={() => {}}
        onOpenVoice={() => {}}
        onTranscribe={() => {}}
        onPickNotesFile={() => {}}
        onOpenFragment={() => {}}
        onPickImportFile={() => {}}
        onNotice={() => {}}
        onExportBackup={() => {}}
      />,
    );
    expect(html).toContain("记录");
    expect(html).toContain('aria-label="更多记录方式"');
    expect(html).toContain('aria-haspopup="menu"');
    expect(html).not.toContain('aria-label="导出备份"');
    expect(html).not.toContain("ws-pane-controls");
    expect(html).not.toContain('aria-label="收起导航栏"');
    expect(html).not.toContain('aria-label="收起内容列表"');
    const collapsedDesktopHeader = renderToStaticMarkup(
      <WorkspaceHeader
        compact={false}
        navToggleRef={createRef<HTMLButtonElement>()}
        addRef={createRef<HTMLButtonElement>()}
        navAction="展开导航栏"
        navShown={false}
        listAction="收起内容列表"
        listShown
        showListToggle
        listControlsId="workspace-list"
        showCrumb
        pageTitle="收件箱"
        captureShortcut="⌘N"
        disabled={false}
        asrEnabled={false}
        onToggleNavigation={() => {}}
        onToggleList={() => {}}
        onOpenCapture={() => {}}
        onOpenInk={() => {}}
        onOpenVoice={() => {}}
        onTranscribe={() => {}}
        onPickNotesFile={() => {}}
        onOpenFragment={() => {}}
        onPickImportFile={() => {}}
        onNotice={() => {}}
        onExportBackup={() => {}}
      />,
    );
    expect(collapsedDesktopHeader).not.toContain("ws-pane-controls");
    expect(collapsedDesktopHeader).not.toContain('aria-label="展开导航栏"');
    const compactHeader = renderToStaticMarkup(
      <WorkspaceHeader
        compact
        navToggleRef={createRef<HTMLButtonElement>()}
        addRef={createRef<HTMLButtonElement>()}
        navAction="展开导航栏"
        navShown={false}
        listAction="收起内容列表"
        listShown
        showListToggle
        listControlsId="workspace-list"
        showCrumb
        pageTitle="收件箱"
        captureShortcut="⌘N"
        disabled={false}
        asrEnabled={false}
        onToggleNavigation={() => {}}
        onToggleList={() => {}}
        onOpenCapture={() => {}}
        onOpenInk={() => {}}
        onOpenVoice={() => {}}
        onTranscribe={() => {}}
        onPickNotesFile={() => {}}
        onOpenFragment={() => {}}
        onPickImportFile={() => {}}
        onNotice={() => {}}
        onExportBackup={() => {}}
      />,
    );
    expect(compactHeader).toContain("ws-pane-controls");
    expect(compactHeader).toContain('aria-label="展开导航栏"');
    expect(compactHeader).toContain('aria-label="收起内容列表"');
  });
});
