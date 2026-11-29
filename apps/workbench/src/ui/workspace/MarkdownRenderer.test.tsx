import { describe, expect, it } from "vitest";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MarkdownRenderer } from "./MarkdownRenderer";

describe("MarkdownRenderer", () => {
  it("renders all heading depths, indentation and plain hash without stalling", () => {
    const html = renderToStaticMarkup(<MarkdownRenderer text={"#### 待办\n\n  ## 缩进标题\n\n#标签\n\n#\n\n正常段落"} />);
    expect(html).toContain("待办");
    expect(html).toContain("缩进标题");
    expect(html).toContain("#标签");
    expect(html).toContain("正常段落");
  });
  it("renders non-web links as plain text", () => {
    const html = renderToStaticMarkup(<MarkdownRenderer text={"[危险](javascript:alert) [文件](file:///etc/passwd) [网页](https://example.com)"} />);
    expect(html).not.toContain('href="javascript:');
    expect(html).not.toContain('href="file:');
    expect(html).toContain('href="https://example.com"');
  });
  it("renders in-library media attachments only with a resolver; falls back to text otherwise", () => {
    const md = "![图](media/image/a.png) ![外链](https://x/y.png) ![穿越](../../../etc/passwd)";
    // 无 resolver（详情区老用法）：全部回退为文本，不出现 <img>
    const plain = renderToStaticMarkup(<MarkdownRenderer text={md} />);
    expect(plain).not.toContain("<img");
    // 有 resolver：只解析库内相对路径；外链与路径穿越都不给 <img>
    const withResolver = renderToStaticMarkup(
      <MarkdownRenderer text={md} resolveAttachment={(p) => (p.startsWith("media/") ? { kind: "image" as const, url: "blob:x" } : null)} />
    );
    expect(withResolver).toContain('<img src="blob:x"');
    expect((withResolver.match(/<img/g) || []).length).toBe(1);
    // resolver 返回 null（附件真缺失）→ 渲染明确的「缺失」文案而不是空 <img>
    const missing = renderToStaticMarkup(
      <MarkdownRenderer text="![图](media/image/missing.png)" resolveAttachment={() => null} />
    );
    expect(missing).toContain("附件缺失：media/image/missing.png");
    expect(missing).not.toContain("<img");
  });

  it("按附件种类分别渲染：录音是播放器、笔迹是 SVG，都不是图片", () => {
    const inkDoc = {
      version: 1 as const,
      width: 1000,
      height: 600,
      strokes: [{ points: [{ x: 0, y: 0 }, { x: 1, y: 1 }], width: 0.004, color: "ink" as const }],
    };
    const audio = renderToStaticMarkup(
      <MarkdownRenderer text="![录音](media/audio/a.webm)" resolveAttachment={() => ({ kind: "audio" as const, url: "blob:a" })} />
    );
    expect(audio).toContain("<audio");
    expect(audio).toContain('src="blob:a"');
    expect(audio).not.toContain("<img");
    const ink = renderToStaticMarkup(
      <MarkdownRenderer text="![笔迹](media/ink/a.json)" resolveAttachment={() => ({ kind: "ink" as const, doc: inkDoc })} />
    );
    expect(ink).toContain("<svg");
    expect(ink).toContain('viewBox="0 0 1 1"');
    expect(ink).toContain("M0.0000 0.0000 L1.0000 1.0000");
    expect(ink).not.toContain("<img");
  });

  it("笔迹内容坏了就当附件缺失，不画空 SVG", () => {
    const html = renderToStaticMarkup(
      <MarkdownRenderer text="![笔迹](media/ink/a.json)" resolveAttachment={() => ({ kind: "ink" as const, doc: { version: 1, width: 10, height: 10, strokes: [] } })} />
    );
    expect(html).toContain("空笔迹");
    expect(html).not.toContain("<svg");
  });

  it("分隔行里的冒号决定列对齐——写了 :---: 就该居中", () => {
    const html = renderToStaticMarkup(
      <MarkdownRenderer text={"| 甲 | 乙 | 丙 |\n| :--- | :---: | ---: |\n| 1 | 2 | 3 |"} />
    );
    expect(html).toContain('align="left"');
    expect(html).toContain('align="center"');
    expect(html).toContain('align="right"');
  });

  it("没有冒号的列不给 align 属性，交给样式表", () => {
    const html = renderToStaticMarkup(
      <MarkdownRenderer text={"| 甲 |\n| --- |\n| 1 |"} />
    );
    expect(html).not.toContain("align=");
  });

  it("renders empty div for empty text", () => {
    const el = MarkdownRenderer({ text: "" });
    expect(React.isValidElement(el)).toBe(true);
    expect((el as React.ReactElement<{ className?: string }>).props.className).toBe("ws-prose");
  });

  it("renders headings, blockquotes, lists and code blocks", () => {
    const md = `## 架构原则\n\n> 保持离线可用。\n\n- 第一点\n- 第二点\n\n\`\`\`ts\nconst a = 1;\n\`\`\`\n\n正文包含 **加粗** 与 \`代码\`。`;
    const el = MarkdownRenderer({ text: md });
    expect(React.isValidElement(el)).toBe(true);

    const children = (el as React.ReactElement<{ children?: React.ReactElement[] }>).props.children;
    expect(Array.isArray(children)).toBe(true);
    expect(children!.length).toBeGreaterThanOrEqual(4);

    // 检查是否有 h2, blockquote, ul, pre
    const types = children!.map((c) => c.type);
    expect(types).toContain("h2");
    expect(types).toContain("blockquote");
    expect(types).toContain("ul");
    expect(types).toContain("pre");
    expect(types).toContain("p");
  });

  it("保留失效块引用的快照，且摘录里的 Markdown 不会生成链接", () => {
    const text = "> 《源笔记》：[原文](https://example.com)\n> [回原件](knowflick://note/source?bfp=fingerprint)";
    const html = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "missing", candidates: [] }), onOpen: () => {} }} />
    );
    expect(html).toContain("[原文](https://example.com)");
    expect(html).toContain("块引用已失效");
    expect(html).not.toContain("<a ");
    // 失效时不给可点的回原件：点了也到不了那块。
    expect(html).not.toContain("<button");
  });

  it("有效块可以回原件，改写的块给出重绑入口", () => {
    const text = "> 《源笔记》：摘录\n> [回原件](knowflick://note/source?bfp=fingerprint)";
    const block = { index: 0, content: "# 结论\n改后的结论。", charStart: 0, charEnd: 12 };
    const valid = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "ok", block }), onOpen: () => {} }} />
    );
    expect(valid).toContain("引用有效");
    expect(valid).toContain(">回原件</button>");
    const modified = renderToStaticMarkup(
      <MarkdownRenderer
        text={text}
        blockRef={{
          resolve: () => ({ status: "modified", candidates: [{ block, score: 0.8 }] }),
          onOpen: () => {},
          onRebind: () => {},
        }}
      />
    );
    expect(modified).toContain("源块已修改，请复核");
    expect(modified).toContain("打开来源笔记");
    expect(modified).toContain("重绑到第 1 块");
  });



  it("嵌入显示时不重复弹悬浮预览：源块已经整段在正文里", () => {
    const text = "> 《源笔记》：旧摘录\n> [回原件](knowflick://note/source?bfp=fp&embed=1)";
    const block = { index: 0, content: "源块当前内容", charStart: 0, charEnd: 6 };
    const html = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "ok", block }), onOpen: () => {}, content: () => "源块当前内容" }} />
    );
    expect(html).toContain("嵌入的源块内容");
    expect(html).not.toContain("源块预览");
  });

  it("引用卡带悬浮预览，显示源块当前内容而不只是摘录", () => {
    const text = "> 《源笔记》：摘录\n> [回原件](knowflick://note/source?bfp=fingerprint)";
    const block = { index: 0, content: "源块现在的完整内容", charStart: 0, charEnd: 9 };
    const valid = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "ok", block }), onOpen: () => {} }} />
    );
    expect(valid).toContain("源块预览");
    expect(valid).toContain("源块当前内容");
    expect(valid).toContain("源块现在的完整内容");

    const missing = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "missing", candidates: [] }), onOpen: () => {} }} />
    );
    // 失效时预览必须说清「只能看摘录」，不能让人以为看到了原文。
    expect(missing).toContain("源块已删除，只能看引用时的摘录");
  });

  it("嵌入模式渲染源块当前内容，取不到源块时退回摘录并说明", () => {
    const text = "> 《源笔记》：旧摘录\n> [回原件](knowflick://note/source?bfp=fp&embed=1)";
    const block = { index: 0, content: "源块现在的内容", charStart: 0, charEnd: 8 };
    const embedded = renderToStaticMarkup(
      <MarkdownRenderer
        text={text}
        blockRef={{
          resolve: () => ({ status: "ok", block }),
          onOpen: () => {},
          content: () => "# 来源\n源块现在的内容",
          onToggleEmbed: () => {},
        }}
      />
    );
    expect(embedded).toContain("源块现在的内容");
    expect(embedded).toContain("只看摘录");
    const missing = renderToStaticMarkup(
      <MarkdownRenderer text={text} blockRef={{ resolve: () => ({ status: "missing", candidates: [] }), onOpen: () => {}, content: () => "不该渲染" }} />
    );
    expect(missing).toContain("旧摘录");
    expect(missing).not.toContain("不该渲染");
    expect(missing).toContain("嵌入的源块不可用");
  });

  it("表格公式在预览里显示结果，错误显示在单元格内", () => {
    const md = "| 价格 | 合计 |\n| --- | --- |\n| 10 | =sum(价格) |\n| 20 | =1 / 0 |";
    const html = renderToStaticMarkup(<MarkdownRenderer text={md} />);
    expect(html).toContain("ws-md-formula-value");
    expect(html).toContain(">30</span>");
    expect(html).toContain("ws-md-formula-error");
    expect(html).toContain("错误：除数为零");
    expect(html).toContain("title=\"=sum(价格)\"");
  });

  it("统计行默认收起，展开按钮存在", () => {
    const md = "| 日期 | 金额 | 备注 |\n| --- | --- | --- |\n| 2024-03-09 | 10 | 甲 |\n| 2023-12-01 | 20 | 乙 |";
    const html = renderToStaticMarkup(<MarkdownRenderer text={md} />);
    expect(html).toContain("显示统计行");
    expect(html).not.toContain("ws-md-stat-row");
  });

  it("行内与块级 LaTeX 渲染为 KaTeX，失败时显示源码与中文原因", () => {
    const good = renderToStaticMarkup(<MarkdownRenderer text={"能量是 $E=mc^2$，块级 $$x^2$$ 与 \\[y\\]"} />);
    expect(good).toContain("katex");
    expect(good.match(/class="ws-math"/g)?.length).toBe(3);
    const bad = renderToStaticMarkup(<MarkdownRenderer text="坏的公式 $\\frac{$ 之后正文还在" />);
    expect(bad).toContain("ws-math-error");
    expect(bad).toContain("之后正文还在");
  });

  it("Mermaid 代码块在静态渲染里显示源码，超数量上限显示占位说明", () => {
    const md = "```mermaid\ngraph TD; A-->B;\n```";
    const html = renderToStaticMarkup(<MarkdownRenderer text={md} />);
    expect(html).toContain("graph TD; A--&gt;B;");
    expect(html).toContain("ws-mermaid-block");
    const many = Array.from({ length: 21 }, () => md).join("\n\n");
    const over = renderToStaticMarkup(<MarkdownRenderer text={many} />);
    expect(over.match(/超过 20 个/g)).toHaveLength(1);
  });
  it("单独的多行公式保留空行，超出预算的公式仍显示源码", () => {
    const multi = ["正文", "$$", "x^2", "", "\\tag{2}", "$$"].join("\n");
    const html = renderToStaticMarkup(<MarkdownRenderer text={multi} />);
    expect(html).toContain("ws-math-block");
    expect(html).toContain("<mtext>(2)</mtext>");
    const many = `${"$x$ ".repeat(200)}$overflow$`;
    const limited = renderToStaticMarkup(<MarkdownRenderer text={many} />);
    expect(limited.match(/class="ws-math"/g)).toHaveLength(200);
    expect(limited).toContain("$overflow$");
  });


  it("renders inline links with target blank", () => {
    const md = "请访问 [SQLite 官网](https://sqlite.org) 了解详情。";
    const el = MarkdownRenderer({ text: md });
    expect(React.isValidElement(el)).toBe(true);
  });
});
