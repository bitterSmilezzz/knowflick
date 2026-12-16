export type FragmentKind = "link" | "excerpt" | "screenshot" | "idea" | "av_timestamp" | "document" | "other";
export type FragmentStatus = "inbox" | "active" | "archived";

export const FRAGMENT_KIND_OPTIONS: ReadonlyArray<{ value: FragmentKind; label: string }> = [
  { value: "link", label: "链接" },
  { value: "excerpt", label: "选段" },
  { value: "screenshot", label: "截图" },
  { value: "idea", label: "灵感" },
  { value: "av_timestamp", label: "音视频时间点" },
  { value: "document", label: "文档" },
  { value: "other", label: "其他" },
];

export interface CaptureFragmentInput {
  kind: FragmentKind;
  sourceUrl: string;
  intent: string;
  noteTitle: string;
  noteBody?: string;
  site?: string;
  author?: string;
  capturedAt?: number;
  snapshotRef?: string;
}

export interface FragmentRecord {
  noteId: string;
  kind: FragmentKind;
  sourceUrl: string;
  normalizedUrl: string;
  site: string;
  author: string;
  capturedAt: number;
  intent: string;
  status: FragmentStatus;
  snapshotRef: string;
  createdAt: number;
  updatedAt: number;
}

export interface CaptureFragmentResult {
  noteId: string;
  created: boolean;
  jobId?: string;
  revision: number;
  fragment: FragmentRecord;
  dedupeHit?: boolean;
}

/** 表单的前置校验（完整 URL 校验由宿主再做一遍——这里只避免把明显错误发出去）。 */
export function validateCaptureFragmentInput(input: CaptureFragmentInput): string | null {
  const url = input.sourceUrl.trim();
  if (input.kind === "link" && !url) return "链接碎片需要填写来源地址";
  if (url && !/^https?:\/\//i.test(url)) return "来源地址只支持 http/https";
  return null;
}

export function fragmentKindLabel(kind: FragmentKind): string {
  return FRAGMENT_KIND_OPTIONS.find((item) => item.value === kind)?.label ?? "其他";
}
