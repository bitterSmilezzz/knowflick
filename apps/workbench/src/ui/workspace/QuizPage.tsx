/**
 * 知识测验页（批 2-C2 第十四步，右栏最后一支内联页壳）。
 *
 * 抽它是为了满足 C2 的结构目标：右栏每一页都必须是独立组件，Workspace 只做路由。
 *
 * 两个必须保留的点：
 *  1. 页头那句话是**产品承诺**——用户最担心「随便练练会不会打乱复习节奏」，
 *     所以「这是练手，不影响温故复习的到期安排」不能简化掉。
 *  2. `Quiz` 组件在 Workspace 里是 **lazy 加载**的（`lazy(() => import("../StudyViews")...)`），
 *     这里**不能自己 import 组件实例**——那会把懒加载变成同步加载，首屏 bundle 直接变大。
 *     所以用 **type-only 导入**取真实 props 类型（编译期擦除、不影响打包），
 *     组件实例由调用方以 prop 注入。
 */
import type { ComponentType } from "react";
import type { ComponentProps } from "react";
import type { QuizView } from "../StudyViews";

/** 直接取 QuizView 的真实 props 类型，不要自己手写一份——手写的那份迟早与实现漂移。 */
type QuizViewProps = ComponentProps<typeof QuizView>;

export type QuizPageProps = Omit<QuizViewProps, "algorithm"> & {
  /** 是否记录复习历史（只在桌面壳里有库可写）。 */
  recordHistory: boolean;
  /** 已懒加载的测验组件（见文件头第 2 点）。 */
  QuizComponent: ComponentType<QuizViewProps>;
};

export function QuizPage({ QuizComponent, ...quizProps }: QuizPageProps) {
  return (
    <div className="ws-review-page-scroll" data-page="quiz">
      <div className="ws-quiz-head">
        <h1>知识测验</h1>
        <p className="ws-hint">从全库随机抽十张卡来答——这是「练手」，不影响温故复习的到期安排。</p>
      </div>
      <QuizComponent algorithm="fsrs" {...quizProps} />
    </div>
  );
}
