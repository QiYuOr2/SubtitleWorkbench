import { computed, onBeforeUnmount, ref } from "vue";
import {
  api,
  type Cue,
  type Export,
  type Job,
  type Project,
  type ProjectSummary,
  type SpeakerProfile,
  type SubtitleStyle,
} from "../api";
import {
  applyTimingContinuation,
  emptyCue,
  normalizeStyle,
  parseASSCues,
  parseCues,
  SPEAKER_PALETTE,
  timecode,
  type TimingMode,
} from "../subtitles";

interface Snapshot {
  cues: Cue[];
  speakers: SpeakerProfile[];
  style: SubtitleStyle;
}

const MAX_HISTORY = 30;
const ACTIVE_STATUSES = new Set(["queued", "running", "validating", "cancelling"]);

function cloneSnapshot(project: Project): Snapshot {
  return {
    cues: project.cues.map((cue) => ({ ...cue, review: { ...cue.review } })),
    speakers: (project.speakers ?? []).map((sp) => ({ ...sp })),
    style: { ...project.style },
  };
}

export function useWorkbench() {
  const projects = ref<ProjectSummary[]>([]);
  const project = ref<Project>();
  const exports = ref<Export[]>([]);
  const jobs = ref<Job[]>([]);
  const selectedID = ref("");
  const view = ref<"project" | "settings">("project");
  const panel = ref<"cues" | "style" | "speakers" | "exports">("cues");
  const timingMode = ref<TimingMode>("short");
  const busy = ref(false);
  const online = ref(false);
  const dirty = ref(false);
  const error = ref("");
  const notice = ref("");
  const createError = ref("");
  const recentCueIds = ref<string[]>([]);
  const pendingBaselineIds = ref<Set<string> | null>(null);
  const currentTime = ref(0);
  const mediaReloadKey = ref(0);

  const undoStack = ref<Snapshot[]>([]);
  const redoStack = ref<Snapshot[]>([]);
  let pollTimer: number | undefined;
  let lastFinishedJobID = "";

  const orderedCues = computed(() =>
    (project.value?.cues ?? []).slice().sort((a, b) => a.display_start_ms - b.display_start_ms),
  );
  const selected = computed(() =>
    project.value?.cues.find((cue) => cue.id === selectedID.value),
  );
  const activeJob = computed(() => jobs.value.find((item) => ACTIVE_STATUSES.has(item.status)));
  const canUndo = computed(() => undoStack.value.length > 0);
  const canRedo = computed(() => redoStack.value.length > 0);

  function stopPolling() {
    if (pollTimer !== undefined) {
      window.clearInterval(pollTimer);
      pollTimer = undefined;
    }
  }

  function ensurePolling() {
    if (pollTimer !== undefined || !activeJob.value || !project.value) return;
    const targetID = project.value.id;
    pollTimer = window.setInterval(async () => {
      if (!project.value || project.value.id !== targetID) {
        stopPolling();
        return;
      }
      try {
        const list = await api.jobs(targetID);
        jobs.value = list;
        const latest = list[0];
        if (!activeJob.value) {
          stopPolling();
          if (latest && latest.id !== lastFinishedJobID) {
            lastFinishedJobID = latest.id;
            if (latest.status === "succeeded") {
              const refreshed = await api.project(targetID);
              refreshed.style = normalizeStyle(refreshed.style);
              const baseline = pendingBaselineIds.value;
              pendingBaselineIds.value = null;
              project.value = refreshed;
              dirty.value = false;
              undoStack.value = [];
              redoStack.value = [];
              if (latest.kind === "transcribe_range" && baseline) {
                const added = refreshed.cues
                  .filter((c) => !baseline.has(c.id))
                  .sort((a, b) => a.display_start_ms - b.display_start_ms);
                recentCueIds.value = added.map((c) => c.id);
                if (added.length) {
                  selectedID.value = added[0].id;
                  panel.value = "cues";
                } else {
                  selectedID.value = refreshed.cues[0]?.id ?? "";
                }
              } else {
                selectedID.value = refreshed.cues[0]?.id ?? "";
              }
              notice.value = latest.message;
              if (latest.kind === "proxy") mediaReloadKey.value++;
            } else if (latest.status === "failed") {
              error.value = latest.message;
            } else if (latest.status === "cancelled") {
              notice.value = latest.message;
            }
          }
        }
      } catch {
        // Keep polling transiently if local server is busy
      }
    }, 1500);
  }

  onBeforeUnmount(stopPolling);

  function recordHistory() {
    if (!project.value) return;
    undoStack.value.push(cloneSnapshot(project.value));
    if (undoStack.value.length > MAX_HISTORY) undoStack.value.shift();
    redoStack.value = [];
    dirty.value = true;
  }

  function undo() {
    if (!project.value || !undoStack.value.length) return;
    redoStack.value.push(cloneSnapshot(project.value));
    const prev = undoStack.value.pop()!;
    project.value.cues = prev.cues;
    project.value.speakers = prev.speakers;
    project.value.style = prev.style;
    dirty.value = true;
  }

  function redo() {
    if (!project.value || !redoStack.value.length) return;
    undoStack.value.push(cloneSnapshot(project.value));
    const next = redoStack.value.pop()!;
    project.value.cues = next.cues;
    project.value.speakers = next.speakers;
    project.value.style = next.style;
    dirty.value = true;
  }

  async function run(action: () => Promise<void>, dialog = false) {
    if (busy.value) return;
    busy.value = true;
    error.value = "";
    createError.value = "";
    notice.value = "";
    try {
      await action();
      online.value = true;
    } catch (failure) {
      const message = failure instanceof Error ? failure.message : String(failure);
      if (dialog) createError.value = message;
      else error.value = message;
    } finally {
      busy.value = false;
    }
  }

  function applyProject(item: Project, records: Export[], projectJobs: Job[]) {
    stopPolling();
    item.style = normalizeStyle(item.style);
    item.speakers ??= [];
    project.value = item;
    exports.value = records;
    jobs.value = projectJobs;
    lastFinishedJobID = projectJobs[0]?.id ?? "";
    view.value = "project";
    panel.value = "cues";
    currentTime.value = 0;
    dirty.value = false;
    undoStack.value = [];
    redoStack.value = [];
    selectedID.value = item.cues[0]?.id ?? "";
    recentCueIds.value = [];
    ensurePolling();
  }

  function canSwitch() {
    return !dirty.value || window.confirm("放弃当前项目未保存的修改？");
  }

  async function load() {
    await run(async () => {
      projects.value = await api.projects();
      const latest = projects.value[0];
      if (latest) {
        const [item, records, projectJobs] = await Promise.all([
          api.project(latest.id),
          api.exports(latest.id),
          api.jobs(latest.id),
        ]);
        applyProject(item, records, projectJobs);
      }
    });
  }

  function selectProject(id: string) {
    if (project.value?.id === id) {
      view.value = "project";
      return;
    }
    if (!canSwitch()) return;
    void run(async () => {
      const [item, records, projectJobs] = await Promise.all([
        api.project(id),
        api.exports(id),
        api.jobs(id),
      ]);
      applyProject(item, records, projectJobs);
    });
  }

  async function createProject(name: string, mediaPath: string): Promise<boolean> {
    if (!canSwitch()) return false;
    let created = false;
    await run(async () => {
      const item = await api.create(name, mediaPath);
      projects.value.unshift({ id: item.id, name: item.name, revision: item.revision });
      applyProject(item, [], []);
      created = true;
    }, true);
    return created;
  }

  function updateCue(id: string, patch: Partial<Cue>, trackHistory = true) {
    if (!project.value) return;
    const index = project.value.cues.findIndex((item) => item.id === id);
    if (index < 0) return;
    if (trackHistory) recordHistory();
    else dirty.value = true;
    const current = project.value.cues[index];
    const next: Cue = {
      ...current,
      ...patch,
      review: patch.review ? { ...current.review, ...patch.review } : { ...current.review },
    };
    project.value.cues[index] = next;
  }

  function addSpeaker() {
    if (!project.value) return;
    recordHistory();
    project.value.speakers ??= [];
    const idx = project.value.speakers.length + 1;
    project.value.speakers.push({
      id: `speaker_${Date.now().toString(36)}`,
      zh_name: `角色${idx}`,
      ja_name: "",
      color: SPEAKER_PALETTE[(idx - 1) % SPEAKER_PALETTE.length],
    });
  }

  function updateSpeaker(id: string, patch: Partial<SpeakerProfile>, trackHistory = true) {
    if (!project.value) return;
    const idx = (project.value.speakers ?? []).findIndex((sp) => sp.id === id);
    if (idx < 0) return;
    if (trackHistory) recordHistory();
    else dirty.value = true;
    project.value.speakers[idx] = { ...project.value.speakers[idx], ...patch };
  }

  function removeSpeaker(id: string) {
    if (!project.value) return;
    recordHistory();
    project.value.speakers = (project.value.speakers ?? []).filter((sp) => sp.id !== id);
  }

  function updateStyle(patch: Partial<SubtitleStyle>, trackHistory = true) {
    if (!project.value) return;
    if (trackHistory) recordHistory();
    else dirty.value = true;
    project.value.style = { ...project.value.style, ...patch };
  }

  function addCue(): Cue | undefined {
    if (!project.value) return undefined;
    recordHistory();
    const duration = project.value.media.duration_ms;
    const start = Math.min(currentTime.value, Math.max(0, duration - 10));
    const cue = emptyCue(start, Math.min(start + 2000, duration));
    project.value.cues.push(cue);
    selectedID.value = cue.id;
    return cue;
  }

  async function startTranscribeRange(startMs: number, endMs: number, replaceCueId?: string) {
    if (!project.value || activeJob.value) return;
    const duration = project.value.media.duration_ms;
    const s = Math.max(0, Math.min(Math.round(startMs), Math.round(endMs)));
    const e = Math.min(duration || Math.round(endMs), Math.max(s + 100, Math.round(endMs)));
    await run(async () => {
      if (dirty.value) await save();
      if (!project.value) return;
      pendingBaselineIds.value = new Set(project.value.cues.map((c) => c.id));
      const created = await api.createJob(project.value.id, "transcribe_range", {
        start_ms: s,
        end_ms: e,
        replace_cue_id: replaceCueId,
      });
      jobs.value = [created, ...jobs.value.filter((item) => item.id !== created.id)];
      notice.value = replaceCueId
        ? `已开始重新识别本段（${timecode(s)} → ${timecode(e)}）`
        : `已开始区间识别并自动分段（${timecode(s)} → ${timecode(e)}）`;
      ensurePolling();
    });
  }

  function addBlankCueInRange(startMs: number, endMs: number): Cue | undefined {
    if (!project.value) return undefined;
    const duration = project.value.media.duration_ms;
    const s = Math.max(0, Math.min(Math.round(startMs), Math.round(endMs)));
    const e = Math.min(duration || Math.round(endMs), Math.max(s + 100, Math.round(endMs)));
    recordHistory();
    const cue = emptyCue(s, e);
    project.value.cues.push(cue);
    selectedID.value = cue.id;
    recentCueIds.value = [cue.id];
    panel.value = "cues";
    notice.value = `已在 ${timecode(s)} → ${timecode(e)} 新建空白字幕，可直接输入原文`;
    return cue;
  }

  function removeCueById(id: string) {
    if (!project.value || !id) return;
    recordHistory();
    project.value.cues = project.value.cues.filter((cue) => cue.id !== id);
    if (selectedID.value === id) {
      selectedID.value = orderedCues.value[0]?.id ?? "";
    }
  }

  function removeSelectedCue() {
    if (!project.value || !selectedID.value) return;
    recordHistory();
    project.value.cues = project.value.cues.filter((cue) => cue.id !== selectedID.value);
    selectedID.value = orderedCues.value[0]?.id ?? "";
  }

  function splitSelectedCue() {
    if (!project.value || !selected.value) return;
    const current = selected.value;
    const splitAt =
      currentTime.value > current.display_start_ms + 50 &&
      currentTime.value < current.display_end_ms - 50
        ? currentTime.value
        : Math.round((current.display_start_ms + current.display_end_ms) / 2);
    if (splitAt <= current.display_start_ms || splitAt >= current.display_end_ms) return;
    recordHistory();
    const oldDisplayEnd = current.display_end_ms;
    const oldSpeechEnd = Math.max(current.speech_end_ms, splitAt + 1);
    const second: Cue = {
      id: crypto.randomUUID(),
      speech_start_ms: splitAt,
      speech_end_ms: oldSpeechEnd,
      display_start_ms: splitAt,
      display_end_ms: oldDisplayEnd,
      source_text: current.source_text,
      target_text: current.target_text,
      speaker: current.speaker,
      locked: false,
      review: { source: "pending", translation: "pending", speaker: "pending" },
    };
    const index = project.value.cues.findIndex((item) => item.id === current.id);
    project.value.cues[index] = {
      ...current,
      display_end_ms: splitAt,
      speech_end_ms: Math.min(current.speech_end_ms, splitAt),
      review: { ...current.review },
    };
    project.value.cues.push(second);
    selectedID.value = second.id;
    notice.value = "已在当前时间点拆分为两条字幕";
  }

  function mergeWithNextCue() {
    if (!project.value || !selectedID.value) return;
    const list = orderedCues.value;
    const index = list.findIndex((item) => item.id === selectedID.value);
    if (index < 0 || index >= list.length - 1) return;
    const current = list[index];
    const next = list[index + 1];
    recordHistory();
    const merged: Cue = {
      ...current,
      speech_end_ms: Math.max(current.speech_end_ms, next.speech_end_ms),
      display_end_ms: Math.max(current.display_end_ms, next.display_end_ms),
      source_text: [current.source_text, next.source_text].filter(Boolean).join(" "),
      target_text: [current.target_text, next.target_text].filter(Boolean).join(" "),
      review: { source: "pending", translation: "pending", speaker: current.review.speaker },
    };
    project.value.cues = project.value.cues
      .filter((item) => item.id !== next.id)
      .map((item) => (item.id === current.id ? merged : item));
    notice.value = "已与下一条字幕合并";
  }

  function setTimingMode(mode: TimingMode) {
    if (!project.value) return;
    recordHistory();
    timingMode.value = mode;
    project.value.cues = applyTimingContinuation(project.value.cues, mode);
    notice.value =
      mode === "raw"
        ? "已切换为原始区间（已锁定字幕保持不变）"
        : mode === "short"
          ? "已应用短间隔接续（≤300ms）"
          : "已应用全部连续模式";
  }

  async function importCuesFromFile(file: File) {
    if (!project.value) return;
    const activeID = project.value.id;
    await run(async () => {
      if (file.size > 8 * 1024 * 1024) throw new Error("字幕文件须小于 8 MB");
      const rawText = await file.text();
      const cues = file.name.toLowerCase().endsWith(".ass") ? parseASSCues(rawText) : parseCues(rawText);
      if (project.value?.id !== activeID) return;
      if (project.value.cues.length + cues.length > 10000) {
        throw new Error("项目最多保存 10,000 条字幕");
      }
      const ids = new Set(project.value.cues.map((cue) => cue.id));
      for (const cue of cues) {
        if (!cue.id.trim() || ids.has(cue.id)) throw new Error("字幕 ID 为空或与其他字幕重复");
        ids.add(cue.id);
      }
      recordHistory();
      project.value.cues.push(...cues);
      selectedID.value = cues[0].id;
      notice.value = `已导入 ${cues.length} 条字幕，请保存`;
    });
  }

  async function save() {
    if (!project.value || !dirty.value) return;
    const saved = await api.save(project.value);
    saved.style = normalizeStyle(saved.style);
    project.value = saved;
    const summary = projects.value.find((p) => p.id === saved.id);
    if (summary) summary.revision = saved.revision;
    dirty.value = false;
  }

  function startJob(kind: "transcribe" | "translate" | "burn" | "proxy", startNotice: string) {
    if (!project.value || activeJob.value) return;
    void run(async () => {
      await save();
      if (!project.value) return;
      const created = await api.createJob(project.value.id, kind);
      jobs.value.unshift(created);
      notice.value = startNotice;
      ensurePolling();
    });
  }

  const startTranscribe = () =>
    startJob("transcribe", "已开始提取音轨并识别字幕，可在顶部或「导出与任务」查看进度");
  const startTranslate = () =>
    startJob("translate", "已开始批量自动翻译，已完成批次会自动保存");
  const startBurn = () =>
    startJob("burn", "已开始 FFmpeg 压制视频（文件名自动附加短时间戳，不会覆盖原视频）");
  const startProxy = () =>
    startJob("proxy", "正在后台生成 H.264 审片代理（导出与压制仍使用原视频）");

  function shiftUnlockedCues(deltaMs: number) {
    if (!project.value || !Number.isFinite(deltaMs) || deltaMs === 0) return;
    const duration = project.value.media.duration_ms;
    recordHistory();
    let count = 0;
    project.value.cues = project.value.cues.map((cue) => {
      if (cue.locked) return cue;
      const len = cue.display_end_ms - cue.display_start_ms;
      const nextStart = Math.max(0, Math.min(Math.max(0, duration - len), cue.display_start_ms + deltaMs));
      count++;
      return {
        ...cue,
        display_start_ms: Math.round(nextStart),
        display_end_ms: Math.round(nextStart + len),
        review: { ...cue.review },
      };
    });
    notice.value = `已将 ${count} 条未锁定字幕整体平移 ${deltaMs > 0 ? "+" : ""}${deltaMs}ms`;
  }

  async function deleteCurrentProject() {
    if (!project.value) return;
    if (!window.confirm(`确定删除项目「${project.value.name}」及其导出记录与缓存？（不会删除原视频文件）`)) {
      return;
    }
    const targetID = project.value.id;
    await run(async () => {
      await api.deleteProject(targetID);
      projects.value = projects.value.filter((item) => item.id !== targetID);
      project.value = undefined;
      exports.value = [];
      jobs.value = [];
      selectedID.value = "";
      dirty.value = false;
      const next = projects.value[0];
      if (next) {
        const [item, records, projectJobs] = await Promise.all([
          api.project(next.id),
          api.exports(next.id),
          api.jobs(next.id),
        ]);
        applyProject(item, records, projectJobs);
      }
      notice.value = "项目已删除（原视频文件未受影响）";
    });
  }

  function cancelActiveJob() {
    const current = activeJob.value;
    if (!current) return;
    void run(async () => {
      const updated = await api.cancelJob(current.id);
      jobs.value = jobs.value.map((item) => (item.id === updated.id ? updated : item));
    });
  }

  function exportASS() {
    void run(async () => {
      await save();
      if (!project.value) return;
      const record = await api.export(project.value);
      exports.value.unshift(record);
      panel.value = "exports";
      notice.value = "ASS 已生成";
    });
  }

  return {
    projects,
    project,
    exports,
    jobs,
    activeJob,
    selectedID,
    selected,
    orderedCues,
    view,
    panel,
    timingMode,
    busy,
    online,
    dirty,
    error,
    notice,
    createError,
    recentCueIds,
    addBlankCueInRange,
    currentTime,
    mediaReloadKey,
    canUndo,
    canRedo,
    run,
    load,
    selectProject,
    createProject,
    updateCue,
    addSpeaker,
    updateSpeaker,
    removeSpeaker,
    updateStyle,
    addCue,
    startTranscribeRange,
    removeCueById,
    removeSelectedCue,
    splitSelectedCue,
    mergeWithNextCue,
    setTimingMode,
    importCuesFromFile,
    save,
    startTranscribe,
    startTranslate,
    startBurn,
    startProxy,
    shiftUnlockedCues,
    deleteCurrentProject,
    cancelActiveJob,
    exportASS,
    undo,
    redo,
  };
}
