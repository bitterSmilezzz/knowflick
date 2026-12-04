import { Component, type ErrorInfo, type ReactNode } from "react";
import { invoke } from "../shell/bridge/invoke";
import { inShell } from "../shell/platform";

interface Props {
  children: ReactNode;
}

interface State {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    console.error("ErrorBoundary caught an error:", error, errorInfo);
    // 崩溃取证：光 console.error 没用——打包后的 .app 没有终端，用户看不到、
    // 我们也拿不到。写进后端的按天日志，并带上**当前页面名**，
    // 否则只知道「工作台崩了」，不知道崩在哪一屏。
    if (!inShell()) return;
    const page =
      typeof window !== "undefined" && typeof window.location?.href === "string"
        ? window.location.href.split("#").pop() || window.location.pathname
        : "未知页面";
    try {
      void invoke("report_frontend_crash", {
        kind: "errorboundary",
        message: `页面 ${page}：${error.message || "未知渲染错误"}`,
        stack: `${errorInfo.componentStack ?? ""}`.slice(0, 2000),
      }).catch(() => {
        // 上报失败就是失败：绝不再抛，否则绕回错误边界变成死循环。
      });
    } catch {
      // 同上。
    }
  }

  render() {
    if (this.state.hasError) {
      return (
        <div style={{ padding: "32px", color: "var(--fg, #111)", background: "var(--bg, #fafafa)", minHeight: "100vh" }}>
          <h2 style={{ fontSize: "1.25rem", color: "#e11d48", marginBottom: "8px" }}>工作台遇到了意外错误</h2>
          <p style={{ color: "#666", fontSize: "0.9rem", marginBottom: "16px" }}>
            {this.state.error?.message || "未知渲染错误"}
          </p>
          <button
            type="button"
            style={{
              padding: "8px 16px",
              background: "#2563eb",
              color: "#fff",
              border: "none",
              borderRadius: "6px",
              cursor: "pointer",
              fontWeight: 500,
            }}
            onClick={() => {
              this.setState({ hasError: false, error: null });
              window.location.reload();
            }}
          >
            刷新工作台
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}
