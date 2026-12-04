import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { VerificationPanel, fromDateInput, toDateInput } from "./VerificationPanel";

vi.mock("../../shell/store", () => ({
  getVerification: vi.fn(async () => ({
    targetKind: "note", targetId: "n1", state: "unverified", owner: "", note: "",
    dueAt: null, updatedAt: 0, dueForReview: false,
  })),
  setVerification: vi.fn(async () => true),
  verificationLog: vi.fn(async () => []),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<VerificationPanel targetKind="note" targetId="n1" />);
}

describe("核实状态面板", () => {
  it("浏览器体验不渲染（没有核实存储）", () => {
    expect(render(false)).toBe("");
  });

  it("三个状态按钮都在，并写明到期不改状态、不删内容", () => {
    const html = render(true);
    expect(html).toContain('data-action="verification-verified"');
    expect(html).toContain('data-action="verification-pending"');
    expect(html).toContain("不会把状态改成「已过期」");
    expect(html).toContain("复核记录只增不改");
  });
})

describe("日期与毫秒互转", () => {
  it.each([
    [2026, 10, 30],
    [2024, 0, 1],
    [2026, 11, 31],
])("往返一致：%i-%i-%i", (y, m, d) => {
    const ms = new Date(y, m, d).getTime();
    const text = toDateInput(ms);
    expect(fromDateInput(text)).toBe(ms);
  });

  it.each(["", "2026-1-1", "abc", "2026/11/30"])(
    "非法输入 %j 返回 null，不悄悄当成今天",
    (text) => {
      expect(fromDateInput(text)).toBeNull();
    },
  );
});
