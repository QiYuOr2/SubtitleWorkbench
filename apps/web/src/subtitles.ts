import type { Cue, ReviewState, SpeakerProfile, StyleOverride, SubtitleStyle } from "./api";

export const reviews: Record<ReviewState, string> = {
  pending: "待复核",
  confirmed: "已确认",
  stale: "可能过期",
};

export type TimingMode = "raw" | "short" | "continuous";

export const ZH_FONT_OPTIONS = [
  { label: "微软雅黑 (Microsoft YaHei)", value: "Microsoft YaHei" },
  { label: "思源黑体 (Noto Sans SC)", value: "Noto Sans SC" },
  { label: "苹方 (PingFang SC)", value: "PingFang SC" },
  { label: "宋体 (SimSun)", value: "SimSun" },
] as const;

export const JA_FONT_OPTIONS = [
  { label: "游ゴシック (Yu Gothic)", value: "Yu Gothic" },
  { label: "源ノ角ゴシック (Noto Sans JP)", value: "Noto Sans JP" },
  { label: "メイリオ (Meiryo)", value: "Meiryo" },
  { label: "游明朝 (Yu Mincho)", value: "Yu Mincho" },
] as const;

export const FONT_WEIGHT_OPTIONS = [
  { label: "常规 (400)", value: 400 },
  { label: "中等 (500)", value: 500 },
  { label: "半粗 (600)", value: 600 },
  { label: "粗体 (700)", value: 700 },
] as const;

export const COLOR_SWATCHES = [
  "#FFFFFF",
  "#FEF08A",
  "#BAE6FD",
  "#FECDD3",
  "#D9F99D",
  "#E5E7EB",
] as const;

export function normalizeStyle(style?: Partial<SubtitleStyle>): SubtitleStyle {
  return {
    target_font: style?.target_font || "Microsoft YaHei",
    target_size: style?.target_size ?? 52,
    target_weight: style?.target_weight ?? 600,
    target_color: style?.target_color || "#FFFFFF",
    source_font: style?.source_font || "Yu Gothic",
    source_size: style?.source_size ?? 38,
    source_weight: style?.source_weight ?? 400,
    source_color: style?.source_color || "#E5E7EB",
    order: style?.order === "ja-top" ? "ja-top" : "zh-top",
    bottom_anchor: style?.bottom_anchor ?? 92,
    show_box: style?.show_box ?? true,
    box_mode: style?.box_mode === "fit" ? "fit" : "full",
    box_opacity: style?.box_opacity ?? 68,
    outline_width: style?.outline_width ?? 2,
    safe_margin_pct: style?.safe_margin_pct ?? 5,
    strip_trailing_period: Boolean(style?.strip_trailing_period),
    show_speaker_prefix: Boolean(style?.show_speaker_prefix),
    use_speaker_color: Boolean(style?.use_speaker_color),
  };
}

export function formatSubtitleText(text: string, stripTrailingPeriod: boolean): string {
  const trimmed = text.trim();
  return stripTrailingPeriod ? trimmed.replace(/。$/, "") : trimmed;
}

export function timecode(milliseconds: number, precision = true) {
  const safe = Math.max(0, Math.round(milliseconds));
  const total = Math.floor(safe / 1000);
  const pad = (number: number) => String(number).padStart(2, "0");
  const base = `${pad(Math.floor(total / 3600))}:${pad(Math.floor(total / 60) % 60)}:${pad(total % 60)}`;
  return precision ? `${base}.${String(safe % 1000).padStart(3, "0")}` : base;
}

export function emptyCue(start: number, end: number): Cue {
  return {
    id: crypto.randomUUID(),
    speech_start_ms: start,
    speech_end_ms: end,
    display_start_ms: start,
    display_end_ms: end,
    source_text: "",
    target_text: "",
    speaker: "",
    locked: false,
    review: { source: "pending", translation: "pending", speaker: "pending" },
  };
}

export function applyTimingContinuation(cues: Cue[], mode: TimingMode, maxGapMs = 300): Cue[] {
  const sorted = cues
    .map((cue) => ({ ...cue, review: { ...cue.review } }))
    .sort((a, b) => a.speech_start_ms - b.speech_start_ms);

  for (const cue of sorted) {
    if (cue.locked) continue;
    cue.display_start_ms = cue.speech_start_ms;
    cue.display_end_ms = cue.speech_end_ms;
  }

  if (mode === "raw") return sorted;

  for (let i = 0; i < sorted.length - 1; i++) {
    const current = sorted[i];
    const next = sorted[i + 1];
    if (current.locked && next.locked) continue;
    const curEnd = current.locked ? current.display_end_ms : current.speech_end_ms;
    const nextStart = next.locked ? next.display_start_ms : next.speech_start_ms;
    const gap = nextStart - curEnd;
    if (gap <= 0) {
      if (current.locked && !next.locked && next.display_start_ms < curEnd && curEnd < next.display_end_ms) {
        next.display_start_ms = curEnd;
      } else if (next.locked && !current.locked && current.display_end_ms > nextStart && nextStart > current.display_start_ms) {
        current.display_end_ms = nextStart;
      }
      continue;
    }
    if (mode === "short" && gap > maxGapMs) continue;
    if (current.locked && !next.locked && curEnd < next.display_end_ms) {
      next.display_start_ms = curEnd;
    } else if (next.locked && !current.locked && nextStart > current.display_start_ms) {
      current.display_end_ms = nextStart;
    } else {
      const midpoint = Math.round((curEnd + nextStart) / 2);
      if (midpoint > current.display_start_ms) current.display_end_ms = midpoint;
      if (midpoint < next.display_end_ms) next.display_start_ms = midpoint;
    }
  }

  return sorted;
}

export function parseCues(text: string): Cue[] {
  const data: unknown = JSON.parse(text.replace(/^\uFEFF/, ""));
  if (!Array.isArray(data) || !data.length || data.length > 10000) {
    throw new Error("JSON 须包含 1 至 10,000 条字幕的数组");
  }
  const isTime = (value: unknown): value is number =>
    typeof value === "number" && Number.isInteger(value) && value >= 0 && value <= 359999999;
  const state = (value: unknown): ReviewState =>
    value === "confirmed" || value === "stale" ? value : "pending";
  return data.map((item, index) => {
    const start = item?.speech_start_ms;
    const end = item?.speech_end_ms;
    const displayStart = item?.display_start_ms ?? start;
    const displayEnd = item?.display_end_ms ?? end;
    if (
      !isTime(start) ||
      !isTime(end) ||
      start >= end ||
      !isTime(displayStart) ||
      !isTime(displayEnd) ||
      displayStart >= displayEnd
    ) {
      throw new Error(`第 ${index + 1} 条字幕的起止时间无效`);
    }
    const cue = emptyCue(start, end);
    if (typeof item.id === "string") cue.id = item.id;
    cue.display_start_ms = displayStart;
    cue.display_end_ms = displayEnd;
    if (typeof item.locked === "boolean") cue.locked = item.locked;
    for (const key of ["source_text", "target_text", "speaker"] as const) {
      const value = item[key];
      if (value === undefined) continue;
      if (typeof value !== "string") throw new Error(`第 ${index + 1} 条字幕的 ${key} 须为文本`);
      cue[key] = value;
    }
    for (const key of ["source", "translation", "speaker"] as const) {
      cue.review[key] = state(item.review?.[key]);
    }
    return cue;
  });
}

export const SPEAKER_PALETTE = [
  "#93C5FD",
  "#FDA4AF",
  "#86EFAC",
  "#FDE047",
  "#C4B5FD",
  "#FDBA74",
] as const;

export function resolveSpeaker(
  speakers: SpeakerProfile[] | undefined,
  speakerKey: string,
): { zhName: string; jaName: string; color?: string } {
  const key = speakerKey.trim();
  if (!key) return { zhName: "", jaName: "" };
  const found = speakers?.find((item) => item.id === key);
  if (!found) return { zhName: key, jaName: key };
  const zh = found.zh_name.trim() || found.id;
  const ja = found.ja_name.trim() || zh;
  return { zhName: zh, jaName: ja, color: found.color || undefined };
}

function parseASSTime(value: string): number | null {
  const match = /^(\d+):(\d{2}):(\d{2})\.(\d{2})$/.exec(value.trim());
  if (!match) return null;
  const h = Number(match[1]);
  const m = Number(match[2]);
  const sec = Number(match[3]);
  const cs = Number(match[4]);
  return ((h * 3600 + m * 60 + sec) * 100 + cs) * 10;
}

export function parseASSCues(text: string): Cue[] {
  const lines = text.replace(/^\uFEFF/, "").split(/\r?\n/);
  const cues: Cue[] = [];
  for (const raw of lines) {
    if (!raw.startsWith("Dialogue:")) continue;
    const body = raw.slice("Dialogue:".length).trim();
    const parts: string[] = [];
    let start = 0;
    for (let commas = 0; commas < 9; commas++) {
      const idx = body.indexOf(",", start);
      if (idx === -1) break;
      parts.push(body.slice(start, idx));
      start = idx + 1;
    }
    if (parts.length < 9) continue;
    const rawText = body.slice(start);
    const startMs = parseASSTime(parts[1]);
    const endMs = parseASSTime(parts[2]);
    if (startMs === null || endMs === null || endMs <= startMs) continue;
    const speaker = parts[4].trim();
    const segments = rawText
      .split(/\\N/i)
      .map((seg) => seg.replace(/\{[^}]*\}/g, "").trim())
      .filter(Boolean);
    if (!segments.length) continue;
    const cue = emptyCue(startMs, endMs);
    cue.speaker = speaker;
    if (segments.length >= 2) {
      cue.target_text = segments[0];
      cue.source_text = segments.slice(1).join(" ");
    } else {
      cue.source_text = segments[0];
    }
    cues.push(cue);
  }
  if (!cues.length) throw new Error("ASS 文件中未找到可解析的 Dialogue 字幕事件");
  if (cues.length > 10000) throw new Error("ASS 字幕超出 10,000 条上限");
  return cues;
}

export function resolveEffectiveStyle(
  base: SubtitleStyle,
  speakerOverride?: StyleOverride,
  cueOverride?: StyleOverride,
): SubtitleStyle {
  return normalizeStyle({
    ...base,
    ...(speakerOverride ?? {}),
    ...(cueOverride ?? {}),
  });
}
