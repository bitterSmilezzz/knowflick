import type { KnowledgeCard } from "../../domain/card";
import { existingKeys } from "../../domain/contentHash";
import { buildImportReport, type ImportReport } from "../../domain/importReport";
import { parseNotesFile } from "../../domain/notes";
import type { RawMaterial } from "./backupRestore";
import { runImportBatch } from "./importBatch";
import { emptyImportOutcome, importReceipt, nearDupeNotice } from "./importReport";
import type { WorkspacePage } from "./workspaceRoutes";

/** 将 Markdown / JSON 笔记文件批量拆分为原子知识卡并给出持久回执。 */
export async function importNotesToCardsAction(
  files: FileList | File[],
  ports: {
    act: (action: () => Promise<void>) => Promise<void>;
    updateCard: (card: KnowledgeCard) => Promise<void>;
    navigate: (page: WorkspacePage) => void;
    setSource: (source: "material" | "card" | "all") => void;
    setNotice: (message: string) => void;
    setStickyNotice: (message: string) => void;
    setError: (message: string) => void;
  },
): Promise<void> {
  const list = Array.from(files);
  const ok: string[] = [];
  const failed: Array<{ name: string; reason: string }> = [];
  try {
    await ports.act(async () => {
      for (const [index, f] of list.entries()) {
        ports.setNotice(`正在转换 ${index + 1}/${list.length}：${f.name}`);
        try {
          const text = await f.text();
          const cards = parseNotesFile(text, f.name);
          if (cards.length === 0) throw new Error("这个文件里没有能转成知识卡的内容");
          for (const card of cards) await ports.updateCard(card);
          ok.push(`${f.name}（${cards.length} 张）`);
        } catch (err) {
          failed.push({ name: f.name, reason: err instanceof Error ? err.message : String(err) });
        }
      }
      if (ok.length) {
        ports.navigate("library");
        ports.setSource("card");
      }
      if (!ok.length && failed.length) {
        ports.setError(`没有转成知识卡：${failed.map((f) => `${f.name}（${f.reason}）`).join("；")}`);
      } else if (failed.length) {
        ports.setStickyNotice(`已转换 ${ok.length} 个文件；${failed.length} 个失败：${failed.map((f) => f.name).join("、")}`);
        ports.setError(`以下文件没有转换：${failed.map((f) => `${f.name}（${f.reason}）`).join("；")}`);
      } else {
        ports.setStickyNotice(`已转换 ${ok.length} 个文件：${ok.join("、")}`);
      }
    });
  } catch (e) {
    ports.setError(`转换中断，已完成的保留：${String(e)}`);
  }
}

/** 批量导入素材文件并持久化导入转换报告。 */
export async function importFilesBatchAction(
  files: FileList | File[],
  ports: {
    dir: string;
    materials: RawMaterial[];
    act: (action: () => Promise<void>) => Promise<void>;
    importOneFile: (f: File, ok: string[], skipped: string[], seen: Set<string>, nearDupeHints: string[]) => Promise<void>;
    navigate: (page: WorkspacePage) => void;
    saveLastImportReport: (report: ImportReport, dir: string) => Promise<void>;
    setLastImportReport: (report: ImportReport) => void;
    setNotice: (message: string) => void;
    setError: (message: string) => void;
  },
): Promise<void> {
  const list = Array.from(files);
  const outcome = emptyImportOutcome();
  const { ok, skipped, failed, nearDupeHints } = outcome;
  const seen = existingKeys(ports.materials);
  try {
    await ports.act(async () => {
      await runImportBatch(list, outcome, {
        notify: ports.setNotice,
        importOne: (file) => ports.importOneFile(file, ok, skipped, seen, nearDupeHints),
      });
      if (ok.length) ports.navigate("library");
      const report = buildImportReport({ ok, skipped, failed });
      await ports.saveLastImportReport(report, ports.dir);
      ports.setLastImportReport(report);
      const dupeNotice = nearDupeNotice(nearDupeHints);
      if (dupeNotice) ports.setError(dupeNotice);
      const receipt = importReceipt({ ok, skipped, failed, nearDupeHints });
      if (receipt.allFailed) {
        ports.setError(`没有文件导入成功：${receipt.failedList}`);
      } else {
        ports.setNotice(receipt.summary);
        if (failed.length) ports.setError(`以下文件没有导入：${receipt.failedList}`);
      }
    });
  } catch (e) {
    ports.setError(`导入中断，已保存内容保留：${String(e)}`);
  }
}
