export interface Media {
  name: string;
  duration_ms: number;
  width: number;
  height: number;
  video_codec: string;
  audio_codec: string;
}

export type ReviewState = "pending" | "confirmed" | "stale";

export interface Cue {
  id: string;
  speech_start_ms: number;
  speech_end_ms: number;
  display_start_ms: number;
  display_end_ms: number;
  source_text: string;
  target_text: string;
  speaker: string;
  locked?: boolean;
  review: { source: ReviewState; translation: ReviewState; speaker: ReviewState };
}

export type BilingualOrder = "zh-top" | "ja-top";

export interface SubtitleStyle {
  target_font: string;
  target_size: number;
  target_color: string;
  source_font: string;
  source_size: number;
  source_color: string;
  order: BilingualOrder;
  bottom_anchor: number;
  box_opacity: number;
  outline_width: number;
  safe_margin_pct: number;
  strip_trailing_period: boolean;
}

export interface ProjectSummary {
  id: string;
  name: string;
  revision: number;
}

export interface Project extends ProjectSummary {
  media: Media;
  cues: Cue[];
  style: SubtitleStyle;
}

export interface Export {
  id: string;
  revision: number;
  name: string;
  created_at: string;
}

export interface Settings {
  ffmpeg: string;
  ffprobe: string;
}

export interface ToolStatus {
  name: string;
  path: string;
  version: string;
  error: string;
}

let session: string | undefined;

async function request<T>(path: string, method = "GET", data?: unknown): Promise<T> {
  const headers = new Headers();
  if (method !== "GET") {
    session ??= (await request<{ token: string }>("/session")).token;
    headers.set("X-Workbench-Session", session);
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch("/api" + path, {
    method,
    headers,
    body: data === undefined ? undefined : JSON.stringify(data),
  });
  if (response.status === 403) session = undefined;
  const result = await response.json().catch(() => null);
  if (!response.ok || result === null) {
    throw new Error(result?.error ?? "本地服务暂不可用");
  }
  return result as T;
}

export const api = {
  projects: () => request<ProjectSummary[]>("/projects"),
  project: (id: string) => request<Project>("/projects/" + id),
  create: (name: string, media_path: string) =>
    request<Project>("/projects", "POST", { name, media_path }),
  save: ({ id, revision, cues, style }: Project) =>
    request<Project>("/projects/" + id, "PUT", { revision, cues, style }),
  exports: (id: string) => request<Export[]>(`/projects/${id}/exports`),
  export: ({ id, revision }: Project) =>
    request<Export>(`/projects/${id}/exports`, "POST", { revision }),
  settings: () => request<Settings>("/settings"),
  saveSettings: (settings: Settings) => request<Settings>("/settings", "PUT", settings),
  checkTools: (settings: Settings) => request<ToolStatus[]>("/tools/check", "POST", settings),
  pickPath: (kind: "file" | "folder", preset?: "media" | "exe") =>
    request<{ path: string }>("/system/pick-path", "POST", { kind, preset }),
};
