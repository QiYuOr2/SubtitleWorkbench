import type { Cue, ReviewState } from "./api";

export const reviews: Record<ReviewState, string> = {
  pending: "待复核",
  confirmed: "已确认",
  stale: "可能过期",
};

export function timecode(milliseconds: number, precision = true) {
  const total = Math.floor(milliseconds / 1000);
  const pad = (number: number) => String(number).padStart(2, "0");
  const base = `${pad(Math.floor(total / 3600))}:${pad(Math.floor(total / 60) % 60)}:${pad(total % 60)}`;
  return precision ? `${base}.${String(milliseconds % 1000).padStart(3, "0")}` : base;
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
    review: { source: "pending", translation: "pending", speaker: "pending" },
  };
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
