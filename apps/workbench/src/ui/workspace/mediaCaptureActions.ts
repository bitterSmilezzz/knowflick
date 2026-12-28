import { DEFAULT_ASR_MODEL, realtimeFactor, titleFromTranscript } from "../../domain/asr";
import { formatDuration } from "../../domain/ink";
import { makeMaterial } from "./model";
import type { WorkspacePage } from "./workspaceRoutes";

/** 从插件配置里读取本地语音识别模型名，缺省回退默认模型。 */
export function resolveAsrModel(raw: Record<string, unknown>): string {
  const plugins = raw.plugins as Record<string, { preferences?: Record<string, unknown> }> | undefined;
  return (plugins?.["official-speech-asr"]?.preferences?.model as string | undefined) ?? DEFAULT_ASR_MODEL;
}

export interface AsrModelStatusResult {
  installed: boolean;
}

export interface AsrTranscribeResult {
  text: string;
  audioMs: number;
  elapsedMs: number;
}

export interface SaveVoiceNotePorts {
  dir: string;
  inShell: () => boolean;
  asrEnabled: boolean;
  rawSettings: Record<string, unknown>;
  saveMedia: (kind: "audio", mime: string, bytes: Uint8Array, dir: string) => Promise<string>;
  asrModelStatus: (model: string) => Promise<AsrModelStatusResult>;
  asrTranscribe: (absolutePath: string, model: string) => Promise<AsrTranscribeResult>;
  updateMaterial: (material: ReturnType<typeof makeMaterial>) => Promise<void>;
  closeNotePad: () => void;
  navigate: (page: WorkspacePage) => void;
  setNotice: (message: string) => void;
}

export interface TranscribeAudioPorts {
  inShell: () => boolean;
  asrEnabled: boolean;
  rawSettings: Record<string, unknown>;
  setBusyLabel: (label: string) => void;
  pickAudioFile: () => Promise<string | null>;
  asrModelStatus: (model: string) => Promise<AsrModelStatusResult>;
  asrTranscribe: (path: string, model: string) => Promise<AsrTranscribeResult>;
  updateMaterial: (material: ReturnType<typeof makeMaterial>) => Promise<void>;
  navigate: (page: WorkspacePage) => void;
  setNotice: (message: string) => void;
}

/** 语音笔记：先存音频，再尝试本地转写；转写失败不影响笔记本身。 */
export async function saveVoiceNoteAction(
  blob: Blob,
  durationMs: number,
  ports: SaveVoiceNotePorts,
): Promise<void> {
  if (!ports.inShell()) {
    // 浏览器体验没有可写库目录：音频字节只在内存里，落不了盘。
    // 这里直接失败，不产出一条「已保存」的空壳笔记。
    throw new Error("浏览器体验不保存录音，请在桌面客户端使用语音笔记");
  }
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let mediaPath: string | null = null;
  try {
    mediaPath = await ports.saveMedia("audio", blob.type || "audio/webm", bytes, ports.dir);
  } catch (err) {
    throw new Error(`录音没能存到本机：${err instanceof Error ? err.message : String(err)}`);
  }
  let transcript = "";
  let transcriptNote = "";
  if (ports.inShell() && ports.asrEnabled && mediaPath) {
    try {
      const model = resolveAsrModel(ports.rawSettings);
      const status = await ports.asrModelStatus(model);
      if (!status.installed) {
        transcriptNote = "语音模型尚未下载，录音已保存；到设置里下载模型后可再转写。";
      } else {
        const absolute = mediaPath.startsWith("/") ? mediaPath : `${ports.dir}/${mediaPath}`;
        const result = await ports.asrTranscribe(absolute, model);
        transcript = result.text.trim();
        transcriptNote = transcript ? "已用本地 Whisper 转写，音频没有上传。" : "没有识别出文字，录音已保留。";
      }
    } catch (err) {
      transcriptNote = `录音已保存，但转写失败：${err instanceof Error ? err.message : String(err)}`;
    }
  } else if (!ports.asrEnabled) {
    transcriptNote = "语音转写插件未启用，录音已保存。";
  }
  const stamp = new Date();
  const title = transcript ? titleFromTranscript(transcript) : `语音笔记 · ${stamp.getMonth() + 1}月${stamp.getDate()}日`;
  const body = transcript || `（语音笔记，${formatDuration(durationMs)}；音频以附件保存。）`;
  const material = {
    ...makeMaterial({ title, text: body, url: "" }),
    sourceType: "audio",
    mediaPath,
    mediaSizeBytes: bytes.byteLength,
    metadataJson: JSON.stringify({
      durationMs,
      mime: blob.type || "audio/webm",
      transcript,
      transcribed: !!transcript,
    }),
  };
  await ports.updateMaterial(material);
  ports.closeNotePad();
  ports.navigate("inbox");
  ports.setNotice(`语音笔记已存入收件箱：${formatDuration(durationMs)}。${transcriptNote}`);
}

/** 从磁盘选择音频文件并用本地 Whisper 转写存入收件箱。 */
export async function transcribeAudioFileAction(ports: TranscribeAudioPorts): Promise<void> {
  if (!ports.inShell()) throw new Error("语音转写只在桌面客户端可用");
  ports.setBusyLabel("正在转写语音…");
  if (!ports.asrEnabled) throw new Error("语音转写插件未启用：在设置 →「功能模块与官方插件」里开启");
  const path = await ports.pickAudioFile();
  if (!path) return;

  const model = resolveAsrModel(ports.rawSettings);
  const status = await ports.asrModelStatus(model);
  if (!status.installed) {
    throw new Error(`语音模型 ${model} 尚未下载：去设置 →「功能模块与官方插件」里下载`);
  }

  const result = await ports.asrTranscribe(path, model);
  const text = result.text.trim();
  if (!text) throw new Error("没有识别出文字。可以换更清晰的录音，或在设置里换更大的模型");

  const material = {
    ...makeMaterial({ title: titleFromTranscript(text), text, url: "" }),
    sourceType: "audio",
  };
  await ports.updateMaterial(material);
  ports.navigate("inbox");
  ports.setNotice(
    `语音已转写并存入收件箱：${text.length} 字，音频 ${(result.audioMs / 1000).toFixed(1)} 秒，` +
      `耗时 ${(result.elapsedMs / 1000).toFixed(1)} 秒（${realtimeFactor(result.audioMs, result.elapsedMs)}）`,
  );
}
