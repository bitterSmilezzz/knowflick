import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/**
 * 浏览器模式下 completeChat 的真实行为。
 *
 * 为什么要测这一段（2026-12-13）：store.ts 的行覆盖率只有 13.93%（34/244），
 * 但绝大多数函数是 `return invoke(...)` 的薄转发——给它们套 mock 只是在凑数字。
 * 真正有分支、错了会出事的是这几个：
 *   · 请求头要按服务商分化（Anthropic 用 x-api-key + anthropic-version，其余用 Bearer）；
 *   · 超时与跨域被拒绝必须给出**不同**的提示，否则用户不知道该等还是该换；
 *   · 响应要同时认得两种格式（OpenAI 的 choices[0].message.content、
 *     Anthropic 风格的 content[0].text），否则换个服务商就"请求成功但没有输出"；
 *   · 错误响应里的原文必须走 redactSecrets，否则 401 里回显的 key 会进界面。
 *
 * 这些都只在**浏览器分支**存在——桌面壳走 Go 侧 reqwest，不受这里影响。
 */

// inShell 必须是 false，才走浏览器分支。
vi.mock("./platform", () => ({ inShell: () => false }));

const { completeChat } = await import("./store");

const okResponse = (body: unknown) =>
  ({ ok: true, status: 200, text: async () => JSON.stringify(body) }) as Response;

describe("completeChat 浏览器分支", () => {
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("OpenAI 风格响应取 choices[0].message.content", async () => {
    fetchMock.mockResolvedValue(okResponse({ choices: [{ message: { content: "答案甲" } }] }));
    await expect(completeChat("https://api.example.com/v1/chat", "k", "{}")).resolves.toBe("答案甲");
  });

  it("Anthropic 风格响应取 content[0].text", async () => {
    fetchMock.mockResolvedValue(okResponse({ content: [{ text: "答案乙" }] }));
    await expect(completeChat("https://api.anthropic.com/v1/messages", "k", "{}")).resolves.toBe("答案乙");
  });

  it("两种格式都没有时回落到原始响应文本（不能返回空串让界面白屏）", async () => {
    fetchMock.mockResolvedValue(okResponse({ unexpected: true }));
    const out = await completeChat("https://api.example.com/v1/chat", "k", "{}");
    expect(out).toContain("unexpected");
  });

  it("Anthropic 端点用 x-api-key 与版本头，不发 Authorization", async () => {
    fetchMock.mockResolvedValue(okResponse({ content: [{ text: "x" }] }));
    await completeChat("https://api.anthropic.com/v1/messages", "sk-test", "{}");
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    const headers = init.headers as Record<string, string>;
    expect(headers["x-api-key"]).toBe("sk-test");
    expect(headers["anthropic-version"]).toBe("2023-06-01");
    expect(headers.Authorization).toBeUndefined();
  });

  it("其他端点用 Bearer，且不带 anthropic-version", async () => {
    fetchMock.mockResolvedValue(okResponse({ choices: [{ message: { content: "x" } }] }));
    await completeChat("https://api.example.com/v1/chat", "sk-test", "{}");
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    const headers = init.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer sk-test");
    expect(headers["anthropic-version"]).toBeUndefined();
  });

  it("没有 key 时不发 Authorization（本地或免鉴权端点）", async () => {
    fetchMock.mockResolvedValue(okResponse({ choices: [{ message: { content: "x" } }] }));
    await completeChat("https://api.example.com/v1/chat", "", "{}");
    const headers = (fetchMock.mock.calls[0][1] as RequestInit).headers as Record<string, string>;
    expect(headers.Authorization).toBeUndefined();
  });

  it("超时给出「120 秒没有响应」而不是跨域提示", async () => {
    const timeout = new DOMException("aborted", "TimeoutError");
    fetchMock.mockRejectedValue(timeout);
    await expect(completeChat("https://api.example.com/v1/chat", "k", "{}")).rejects.toThrow(
      /120 秒没有响应/,
    );
  });

  it("其他网络失败给出跨域提示（这是浏览器模式的实际原因）", async () => {
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(completeChat("https://api.example.com/v1/chat", "k", "{}")).rejects.toThrow(
      /跨域被拒绝/,
    );
  });

  it("非 2xx 的错误原文先脱敏再截断，密钥不进界面", async () => {
    fetchMock.mockResolvedValue({
      ok: false,
      status: 401,
      text: async () => "Incorrect API key provided: sk-proj-abcdefgh12345678",
    } as Response);
    await expect(completeChat("https://api.example.com/v1/chat", "k", "{}")).rejects.toThrow(/API 返回 401/);
    // 再取一次错误信息，确认 key 本体不在里面
    try {
      await completeChat("https://api.example.com/v1/chat", "k", "{}");
    } catch (err) {
      const message = String(err);
      expect(message).not.toContain("sk-proj-abcdefgh12345678");
      expect(message).toContain("已隐藏");
    }
  });
});
