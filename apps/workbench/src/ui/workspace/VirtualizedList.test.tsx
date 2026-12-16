import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { VirtualizedList } from "./VirtualizedList";

describe("虚拟列表组件", () => {
  it("只渲染可见窗口并保留占位高度", () => {
    const items = Array.from({ length: 100 }, (_, index) => `条目 ${index}`);
    const html = renderToStaticMarkup(
      <VirtualizedList
        items={items}
        rowHeight={50}
        viewportHeight={200}
        ariaLabel="测试列表"
        itemKey={(item) => item}
        renderItem={(item) => <span>{item}</span>}
      />,
    );
    expect(html).toContain("条目 0");
    expect(html).toContain("条目 7");
    expect(html).not.toContain("条目 20");
    expect(html).toContain("aria-label=\"测试列表\"");
    expect(html).toContain("height:");
  });

  it("空列表与少量条目正常渲染", () => {
    const empty = renderToStaticMarkup(
      <VirtualizedList items={[] as string[]} ariaLabel="空列表" itemKey={(item) => item} renderItem={(item) => <span>{item}</span>} />,
    );
    expect(empty).toContain("aria-label=\"空列表\"");
    expect(empty).not.toContain("<li");
    const small = renderToStaticMarkup(
      <VirtualizedList items={["a", "b"]} ariaLabel="小列表" itemKey={(item, index) => `${item}-${index}`} renderItem={(item) => <span>{item}</span>} />,
    );
    expect(small).toContain("a");
    expect(small).toContain("b");
  });
});
