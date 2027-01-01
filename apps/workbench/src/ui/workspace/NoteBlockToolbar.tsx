import { findTableAt, setTableColumnAlign, tableCellAt } from "../../domain/tableOps";
import type { TextSelection } from "../../domain/markdownBlocks";

export type TableOpKind = "rowAbove" | "rowBelow" | "rowDelete" | "colLeft" | "colRight" | "colDelete";

export interface NoteBlockToolbarProps {
  tableColumns: string;
  tableCellValue: string;
  linkUrl: string;
  onTableColumnsChange: (value: string) => void;
  onTableCellValueChange: (value: string) => void;
  onLinkUrlChange: (value: string) => void;
  onInsertTable: (columns: string) => void;
  onTableOp: (op: TableOpKind) => void;
  onEditTableCell: () => void;
  onInsertLink: (url: string) => void;
  onCopyBlockReference: () => void;
  currentSelection: () => TextSelection;
  applyBlock: (next: TextSelection) => void;
  setViewError: (message: string) => void;
}

/** 笔记编辑器「插入块」工具栏（表格增删改对齐、链接、块引用）。 */
export function NoteBlockToolbar({
  tableColumns,
  tableCellValue,
  linkUrl,
  onTableColumnsChange,
  onTableCellValueChange,
  onLinkUrlChange,
  onInsertTable,
  onTableOp,
  onEditTableCell,
  onInsertLink,
  onCopyBlockReference,
  currentSelection,
  applyBlock,
  setViewError,
}: NoteBlockToolbarProps) {
  return (
    <details className="ws-adv nv-block-adv">
      <summary>表格、链接与块引用</summary>
      <div className="nv-block-panel" role="group" aria-label="插入块">
        <div className="nv-block-row">
          <input
            className="nv-block-input nv-block-input-grow"
            aria-label="表格列名"
            placeholder="表格列名（逗号分隔）"
            value={tableColumns}
            onChange={(e) => onTableColumnsChange(e.target.value)}
          />
          <button
            type="button"
            className="nv-format"
            aria-label="插入表格"
            title="插入表格骨架（列名用逗号分隔）"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onInsertTable(tableColumns)}
          >
            表格
          </button>
        </div>
        <div className="nv-block-row">
          <div className="nv-block-seg" role="group" aria-label="表格行列操作">
            <button type="button" className="nv-format" aria-label="在上面插一行" title="在光标所在行上面插一行" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("rowAbove")}>+行↑</button>
            <button type="button" className="nv-format" aria-label="在下面插一行" title="在光标所在行下面插一行" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("rowBelow")}>+行↓</button>
            <button type="button" className="nv-format" aria-label="删除这一行" title="删除光标所在行（表头与分隔行不能删）" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("rowDelete")}>-行</button>
            <span className="nv-block-sep" aria-hidden="true" />
            <button type="button" className="nv-format" aria-label="在左边插一列" title="在光标所在列左边插一列" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("colLeft")}>+列←</button>
            <button type="button" className="nv-format" aria-label="在右边插一列" title="在光标所在列右边插一列" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("colRight")}>+列→</button>
            <button type="button" className="nv-format" aria-label="删除这一列" title="删除光标所在列（至少保留一列）" onMouseDown={(e) => e.preventDefault()} onClick={() => onTableOp("colDelete")}>-列</button>
          </div>
        </div>
        <div className="nv-block-row">
          <input
            className="nv-block-input"
            aria-label="单元格内容"
            placeholder="单元格内容"
            value={tableCellValue}
            onChange={(e) => onTableCellValueChange(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") onEditTableCell(); }}
          />
          <button
            type="button"
            className="nv-format"
            aria-label="把光标所在格子改成这个内容"
            title="改光标所在格子（分隔行不能改）"
            onMouseDown={(e) => e.preventDefault()}
            onClick={onEditTableCell}
          >
            改格子
          </button>
          <select
            className="nv-block-input"
            aria-label="这一列的对齐方式"
            value=""
            onChange={(e) => {
              if (!e.target.value) return;
              const selection = currentSelection();
              if (!findTableAt(selection.text, selection.start)) {
                setViewError("光标不在表格里。把光标放进表格的某一行再试。");
                return;
              }
              setViewError("");
              const value = e.target.value;
              const align = value === "default" ? null : (value as "left" | "center" | "right");
              applyBlock(setTableColumnAlign(selection, align));
            }}
          >
            <option value="">列对齐…</option>
            <option value="default">默认</option>
            <option value="left">左对齐</option>
            <option value="center">居中</option>
            <option value="right">右对齐</option>
          </select>
          <button
            type="button"
            className="nv-format"
            aria-label="读入光标所在格子的内容"
            title="把光标所在格子的当前内容填进输入框"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => {
              const cell = tableCellAt(currentSelection());
              if (!cell) { setViewError("光标不在表格的某个格子里（分隔行不能编辑）。"); return; }
              setViewError("");
              onTableCellValueChange(cell.value);
            }}
          >
            读格子
          </button>
        </div>
        <div className="nv-block-row">
          <input
            className="nv-block-input nv-block-input-grow"
            aria-label="链接网址"
            placeholder="链接网址"
            value={linkUrl}
            onChange={(e) => onLinkUrlChange(e.target.value)}
          />
          <button
            type="button"
            className="nv-format"
            aria-label="插入链接"
            title="把选中的文字变成链接（没选中就用网址当文字）"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onInsertLink(linkUrl)}
          >
            链接
          </button>
          <button
            type="button"
            className="nv-format"
            title="选中同一个正文块内的文字，再复制引用"
            onMouseDown={(e) => e.preventDefault()}
            onClick={onCopyBlockReference}
          >
            复制块引用
          </button>
        </div>
      </div>
    </details>
  );
}
