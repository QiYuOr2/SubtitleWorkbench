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
  style_override?: StyleOverride;
  review: { source: ReviewState; translation: ReviewState; speaker: ReviewState };
}

export type BilingualOrder = "zh-top" | "ja-top";

export interface SubtitleStyle {
  target_font: string;
  target_size: number;
  target_weight: number;
  target_color: string;
  source_font: string;
  source_size: number;
  source_weight: number;
  source_color: string;
  order: BilingualOrder;
  bottom_anchor: number;
  show_box: boolean;
  box_mode: "full" | "fit";
  box_opacity: number;
  outline_width: number;
  safe_margin_pct: number;
  strip_trailing_period: boolean;
  show_speaker_prefix: boolean;
  use_speaker_color: boolean;
}

export type StyleOverride = Partial<SubtitleStyle>;

export interface SpeakerProfile {
  id: string;
  zh_name: string;
  ja_name: string;
  color: string;
  style_override?: StyleOverride;
}

export interface ProjectSummary {
  id: string;
  name: string;
  revision: number;
}

export interface Project extends ProjectSummary {
  media: Media;
  cues: Cue[];
  speakers: SpeakerProfile[];
  style: SubtitleStyle;
}

export interface Export {
  id: string;
  revision: number;
  name: string;
  created_at: string;
}

export type ASREngine = "faster-whisper-xxl" | "faster-whisper-python";

export interface Settings {
  ffmpeg: string;
  ffprobe: string;
  asr_engine: ASREngine;
  asr_python: string;
  asr_xxl_path: string;
  asr_model_dir: string;
  asr_language: string;
  asr_device: string;
  asr_compute_type: string;
  asr_diarize: string;
  translate_base_url: string;
  translate_model: string;
  translate_api_key?: string;
  translate_api_key_set?: boolean;
  translate_glossary: string;
  export_dir: string;
}

export interface ToolStatus {
  name: string;
  path: string;
  version: string;
  error: string;
}

export type JobStatus =
  | "queued"
  | "running"
  | "validating"
  | "succeeded"
  | "failed"
  | "cancelling"
  | "cancelled"
  | "interrupted";

export interface LogEntry {
  time: string;
  level: "INFO" | "WARN" | "ERROR";
  scope: string;
  message: string;
}

export interface LogsResponse {
  log_dir: string;
  log_file: string;
  entries: LogEntry[];
}

export interface Job {
  id: string;
  project_id: string;
  kind: string;
  status: JobStatus;
  stage: string;
  progress: number;
  message: string;
  log: string;
  created_at: string;
  updated_at: string;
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


async function requestBlob(path: string, data: unknown): Promise<Blob> {
  const headers = new Headers();
  session ??= (await request<{ token: string }>("/session")).token;
  headers.set("X-Workbench-Session", session);
  headers.set("Content-Type", "application/json");
  const response = await fetch("/api" + path, {
    method: "POST",
    headers,
    body: JSON.stringify(data),
  });
  if (response.status === 403) session = undefined;
  if (!response.ok) {
    const errBody = await response.json().catch(() => null);
    throw new Error(errBody?.error ?? "无法生成验收帧");
  }
  return response.blob();
}

export const api = {
  projects: () => request<ProjectSummary[]>("/projects"),
  waveform: (id: string) => request<{ peaks: number[] }>(`/media/${id}/waveform`),
  project: (id: string) => request<Project>("/projects/" + id),
  create: (name: string, media_path: string) =>
    request<Project>("/projects", "POST", { name, media_path }),
  save: ({ id, revision, cues, speakers, style }: Project) =>
    request<Project>("/projects/" + id, "PUT", { revision, cues, speakers, style }),
  exports: (id: string) => request<Export[]>(`/projects/${id}/exports`),
  export: ({ id, revision }: Project) =>
    request<Export>(`/projects/${id}/exports`, "POST", { revision }),
  jobs: (id: string) => request<Job[]>(`/projects/${id}/jobs`),
  createJob: (
    id: string,
    kind: "transcribe" | "transcribe_range" | "translate" | "burn" | "proxy",
    extra?: { start_ms?: number; end_ms?: number; replace_cue_id?: string },
  ) => request<Job>(`/projects/${id}/jobs`, "POST", { kind, ...extra }),
  cancelJob: (jobId: string) => request<Job>(`/jobs/${jobId}/cancel`, "POST", {}),
  logs: () => request<LogsResponse>("/logs"),
  settings: () => request<Settings>("/settings"),
  saveSettings: (settings: Settings) => request<Settings>("/settings", "PUT", settings),
  checkTools: (settings: Settings) => request<ToolStatus[]>("/tools/check", "POST", settings),
  pickPath: (kind: "file" | "folder", preset?: "media" | "exe") =>
    request<{ path: string }>("/system/pick-path", "POST", { kind, preset }),
  previewFrame: (
    id: string,
    time_ms: number,
    draft?: Pick<Project, "style" | "speakers" | "cues">,
  ) => requestBlob(`/projects/${id}/preview-frame`, { time_ms, ...draft }),
  deleteProject: (id: string) => request<{ deleted: string }>(`/projects/${id}`, "DELETE"),
  retranscribeCue: (id: string, start_ms: number, end_ms: number) =>
    request<{ candidate: string }>(`/projects/${id}/retranscribe-cue`, "POST", { start_ms, end_ms }),
};
