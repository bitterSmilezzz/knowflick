import { describe, expect, it } from "vitest";
import { authorityLabel } from "./learning";
import { authorityKindLabel, formatBytes, mediaUsagePercent } from "./media";

describe("媒体与权威标签纯函数", () => {
  it("formatBytes 处理零值、越界与单位换算", () => {
    expect(formatBytes(-10)).toBe("0 B");
    expect(formatBytes(Number.NaN)).toBe("0 B");
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1024)).toBe("1.0 KB");
    expect(formatBytes(1024 * 1024 * 3.5)).toBe("3.5 MB");
    expect(formatBytes(1024 ** 3 * 2)).toBe("2.0 GB");
    expect(formatBytes(1024 ** 4 * 5)).toBe("5.0 TB");
    expect(formatBytes(1024 ** 5)).toBe("1024 TB");
    expect(formatBytes(1024 * 150)).toBe("150 KB");
  });

  it("mediaUsagePercent 计算并裁剪百分比", () => {
    expect(mediaUsagePercent({ usedBytes: 50, limitBytes: 0 })).toBe(0);
    expect(mediaUsagePercent({ usedBytes: 50, limitBytes: 200 })).toBe(25);
    expect(mediaUsagePercent({ usedBytes: 500, limitBytes: 200 })).toBe(100);
    expect(mediaUsagePercent({ usedBytes: -5, limitBytes: 200 })).toBe(0);
  });

  it("authorityKindLabel 与 authorityLabel 覆盖常见取值", () => {
    expect(authorityKindLabel("audio")).toBe("录音");
    expect(authorityKindLabel("image")).toBe("图片");
    expect(authorityKindLabel("document")).toBe("文档");
    expect(authorityKindLabel("ink")).toBe("手写");
    expect(authorityKindLabel("thumbnail")).toBe("缩略图");
    expect(authorityKindLabel("derived")).toBe("派生件");
    expect(authorityKindLabel("custom")).toBe("custom");
    expect(authorityKindLabel("")).toBe("其它");
    expect(authorityLabel("official_syllabus")).toBe("官方大纲/考试机构");
    expect(authorityLabel("ai_generated")).toBe("AI 生成");
    expect(authorityLabel("unknown-other")).toBe("未知来源");
  });
});
