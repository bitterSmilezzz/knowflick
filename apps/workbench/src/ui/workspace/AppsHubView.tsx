import { Icon } from "./Icon";
import { APP_NAV_GROUPS, SOURCE_HUB_ITEMS, type WorkspacePage } from "./workspaceRoutes";

export interface AppsHubViewProps {
  mailInboxCount: number;
  subscriptionsCount: number;
  reviewEnabled: boolean;
  onNavigate: (page: WorkspacePage) => void;
}

/**
 * 独立「应用」中心卡片墙：替代原本侧边栏里嵌套两层、展开 36 项的折叠树。
 * 四组核心场景（学习 / 洞察 / 记忆 / 产出）+ 底部外部来源（邮箱 / 订阅源 / 碎片收件箱）。
 */
export function AppsHubView({
  mailInboxCount,
  subscriptionsCount,
  reviewEnabled,
  onNavigate,
}: AppsHubViewProps) {
  const countFor = (page: WorkspacePage): number | undefined => {
    if (page === "mail" && mailInboxCount > 0) return mailInboxCount;
    if (page === "subscriptions" && subscriptionsCount > 0) return subscriptionsCount;
    return undefined;
  };

  return (
    <div className="ws-page-scroll">
      <div className="ws-apps-hub" data-page="apps" aria-label="应用中心">
      <header className="ws-apps-hub-head">
        <h1>应用</h1>
        <p className="ws-hint">围绕你的笔记与知识库，按场景打开工具或连接外部来源。</p>
      </header>

      {reviewEnabled ? (
        <section className="ws-apps-group" aria-label="每日复习">
          <button
            type="button"
            className="ws-app-card ws-app-card-featured"
            onClick={() => onNavigate("review")}
          >
            <span className="ws-app-card-icon" aria-hidden="true">
              <Icon name="layers" size={18} />
            </span>
            <span className="ws-app-card-body">
              <span className="ws-app-card-title">温故复习</span>
              <span className="ws-app-card-desc">按记忆算法安排今天的到期知识卡复习。</span>
            </span>
          </button>
        </section>
      ) : null}

      {APP_NAV_GROUPS.map((group) => (
        <section key={group.label} className="ws-apps-group" aria-label={group.label}>
          <h2 className="ws-apps-group-title">{group.label}</h2>
          <div className="ws-apps-grid">
            {group.items.map((item) => (
              <button
                key={item.page}
                type="button"
                className="ws-app-card"
                onClick={() => onNavigate(item.page)}
              >
                <span className="ws-app-card-icon" aria-hidden="true">
                  <Icon name={item.icon} size={17} />
                </span>
                <span className="ws-app-card-body">
                  <span className="ws-app-card-title">{item.label}</span>
                  <span className="ws-app-card-desc">{item.desc}</span>
                </span>
              </button>
            ))}
          </div>
        </section>
      ))}

      <section className="ws-apps-group" aria-label="外部来源">
        <h2 className="ws-apps-group-title">外部来源</h2>
        <div className="ws-apps-grid">
          {SOURCE_HUB_ITEMS.map((item) => {
            const count = countFor(item.page);
            return (
              <button
                key={item.page}
                type="button"
                className="ws-app-card"
                onClick={() => onNavigate(item.page)}
              >
                <span className="ws-app-card-icon" aria-hidden="true">
                  <Icon name={item.icon} size={17} />
                </span>
                <span className="ws-app-card-body">
                  <span className="ws-app-card-title">
                    {item.label}
                    {count !== undefined ? <span className="ws-app-card-count">{count}</span> : null}
                  </span>
                  <span className="ws-app-card-desc">{item.desc}</span>
                </span>
              </button>
            );
          })}
        </div>
      </section>
      </div>
    </div>
  );
}
