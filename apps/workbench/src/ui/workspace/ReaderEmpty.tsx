/**
 * 阅读区空态（批 2-C2 第十二步）。
 *
 * 为什么单独抽：这块是「用户第一次打开应用时看到的唯一内容」，
 * 里面有两条**会被改回去**的设计决定：
 *  1. 空列表时不能只写「暂无内容」——首次打开的用户不知道下一步做什么，
 *     必须给可执行入口（连接邮箱 / 添加订阅，或提示怎么记一条）。
 *  2. 文案说「换个关键词，或清空筛选看看全部内容」，就**必须**有能点的清空按钮
 *     （data-action="clear-search"）——否则用户要自己回搜索框删词，还得记得把标签也点掉。
 *     这个 data-action 还被冒烟用例按选择器断言，改名字会让那条覆盖静默失效。
 *
 * 抽出来后 props 只有 5 个（列表是否为空、查询词、标签、清空回调、导航回调），
 * 依赖面清楚，也不再埋在 254 行的页面分派里。
 */
import { Icon } from "./Icon";

export interface ReaderEmptyProps {
  /** 当前筛选后有没有内容（决定「选择一条」还是「引导」）。 */
  hasEntries: boolean;
  /** 当前搜索词（用于判断是否处于「筛出空」状态）。 */
  query: string;
  /** 当前标签筛选。 */
  tag: string;
  /** 清空搜索与标签。 */
  onClearFilters: () => void;
  /** 跳转到某个页面（邮箱 / 订阅）。 */
  onNavigate: (page: "mail" | "subscriptions") => void;
}

export function ReaderEmpty({ hasEntries, query, tag, onClearFilters, onNavigate }: ReaderEmptyProps) {
  const filteredOut = query.trim().length > 0 || tag.length > 0;
  return (
    <article className="ws-reader" data-workspace-pane="inspector" aria-label="阅读区">
      <div className="ws-empty">
        {hasEntries ? (
          <div className="ws-empty-guide">
            <span className="ws-empty-icon" aria-hidden="true">
              <Icon name="library" size={22} />
            </span>
            <p className="ws-empty-title">选择一条内容，开始阅读</p>
            <span className="ws-empty-sub">从左侧列表点选任意条目查看正文与提炼操作</span>
          </div>
        ) : (
          /* 空列表时右栏不能是一片空白：首次打开的用户会不知道下一步做什么。 */
          <div className="ws-empty-guide" data-empty-onboarding="">
            <span className="ws-empty-icon" aria-hidden="true">
              <Icon name="inbox" size={22} />
            </span>
            <p className="ws-empty-title">
              {filteredOut ? "这个条件下没有内容" : "从一个想法开始"}
            </p>
            <span className="ws-empty-sub">
              {filteredOut ? "换个关键词，或清空筛选看看全部内容" : "点击「记录」、拖入文件或粘贴链接"}
            </span>
            {filteredOut ? (
              // 文案承诺了「清空筛选」，就必须有能点的入口；
              // data-action 还被冒烟按选择器断言，别改名。
              <div className="ws-empty-actions">
                <button className="ws-bordered" type="button" data-action="clear-search" onClick={onClearFilters}>
                  清空搜索与标签
                </button>
              </div>
            ) : (
              <div className="ws-empty-actions">
                <button className="ws-bordered" type="button" onClick={() => onNavigate("mail")}>
                  <Icon name="mail" size={14} /> 连接邮箱
                </button>
                <button className="ws-bordered" type="button" onClick={() => onNavigate("subscriptions")}>
                  <Icon name="rss" size={14} /> 添加订阅
                </button>
              </div>
            )}
          </div>
        )}
      </div>
    </article>
  );
}
