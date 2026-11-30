<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { api } from "../api";
import type { Cue } from "../api";
import { timecode, type TimingMode } from "../subtitles";

const props = defineProps<{
  projectId: string;
  cues: Cue[];
  duration: number;
  currentTime: number;
  selectedID: string;
  timingMode: TimingMode;
}>();

const emit = defineEmits<{
  select: [id: string];
  seek: [ms: number];
  setTimingMode: [mode: TimingMode];
  updateCueTiming: [
    id: string,
    patch: Partial<Pick<Cue, "speech_start_ms" | "speech_end_ms" | "display_start_ms" | "display_end_ms">>,
    recordHistory: boolean,
  ];
  split: [];
  merge: [];
  shiftAll: [deltaMs: number];
}>();

const collapsed = ref(false);
const shiftMs = ref(0);

function applyShift() {
  if (!Number.isFinite(shiftMs.value) || shiftMs.value === 0) return;
  emit("shiftAll", Math.round(shiftMs.value));
  shiftMs.value = 0;
}
const peaks = ref<number[]>([]);
const loadingWave = ref(false);

watch(
  () => props.projectId,
  async (id) => {
    peaks.value = [];
    if (!id) return;
    loadingWave.value = true;
    try {
      const res = await api.waveform(id);
      if (props.projectId === id) peaks.value = res.peaks ?? [];
    } catch {
      peaks.value = [];
    } finally {
      if (props.projectId === id) loadingWave.value = false;
    }
  },
  { immediate: true },
);
const dragLabel = ref("");
const safeDuration = computed(() => Math.max(1, props.duration));

interface DragState {
  id: string;
  track: "speech" | "display";
  mode: "move" | "start" | "end";
  originX: number;
  trackWidth: number;
  initStart: number;
  initEnd: number;
  moved: boolean;
}

let drag: DragState | null = null;
const MIN_DURATION_MS = 100;

function percent(ms: number) {
  return `${(Math.max(0, Math.min(ms, safeDuration.value)) / safeDuration.value) * 100}%`;
}

function handleTrackClick(event: MouseEvent) {
  const target = event.target as HTMLElement;
  if (target.closest("[data-cue-bar]") || target.closest("button")) return;
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
  const ratio = Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width));
  emit("seek", Math.round(ratio * safeDuration.value));
}

function onBarPointerDown(
  cue: Cue,
  track: "speech" | "display",
  mode: "move" | "start" | "end",
  event: PointerEvent,
) {
  const bar = (event.currentTarget as HTMLElement).closest<HTMLElement>("[data-cue-bar]");
  const trackEl = bar?.closest<HTMLElement>(".lane-track");
  if (!bar || !trackEl) return;
  drag = {
    id: cue.id,
    track,
    mode,
    originX: event.clientX,
    trackWidth: Math.max(1, trackEl.getBoundingClientRect().width),
    initStart: track === "speech" ? cue.speech_start_ms : cue.display_start_ms,
    initEnd: track === "speech" ? cue.speech_end_ms : cue.display_end_ms,
    moved: false,
  };
  bar.setPointerCapture(event.pointerId);
  event.stopPropagation();
  event.preventDefault();
}

function onBarPointerMove(event: PointerEvent) {
  if (!drag) return;
  const dx = event.clientX - drag.originX;
  if (!drag.moved && Math.abs(dx) < 3) return;
  const firstMove = !drag.moved;
  drag.moved = true;

  const deltaMs = Math.round((dx / drag.trackWidth) * safeDuration.value);
  let nextStart = drag.initStart;
  let nextEnd = drag.initEnd;
  if (drag.mode === "move") {
    const dur = drag.initEnd - drag.initStart;
    nextStart = Math.max(0, Math.min(safeDuration.value - dur, drag.initStart + deltaMs));
    nextEnd = nextStart + dur;
  } else if (drag.mode === "start") {
    nextStart = Math.max(0, Math.min(drag.initEnd - MIN_DURATION_MS, drag.initStart + deltaMs));
  } else {
    nextEnd = Math.min(
      safeDuration.value,
      Math.max(drag.initStart + MIN_DURATION_MS, drag.initEnd + deltaMs),
    );
  }

  const patch =
    drag.track === "speech"
      ? { speech_start_ms: nextStart, speech_end_ms: nextEnd }
      : { display_start_ms: nextStart, display_end_ms: nextEnd };

  dragLabel.value = `${drag.track === "speech" ? "语音" : "字幕"}：${timecode(nextStart)} → ${timecode(nextEnd)}（${((nextEnd - nextStart) / 1000).toFixed(2)}s）`;
  emit("updateCueTiming", drag.id, patch, firstMove);
}

function onBarPointerUp() {
  if (!drag) return;
  const finished = drag;
  drag = null;
  dragLabel.value = "";
  if (!finished.moved) {
    emit("select", finished.id);
  }
}
</script>

<template>
  <section class="timeline-dock" :class="{ 'is-collapsed': collapsed }" aria-label="双轨时间轴">
    <div class="timeline-toolbar">
      <div class="actions">
        <strong class="dock-title">双轨时间轴</strong>
        <div class="seg-tabs" role="group" aria-label="时间轴接续模式">
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="timingMode === 'raw'"
            @click="emit('setTimingMode', 'raw')"
          >
            原始区间
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="timingMode === 'short'"
            @click="emit('setTimingMode', 'short')"
          >
            短间隔接续
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="timingMode === 'continuous'"
            @click="emit('setTimingMode', 'continuous')"
          >
            全部连续
          </button>
        </div>
        <span class="muted mono drag-hint">
          {{ dragLabel || "可在字幕区间拖动字幕块平移，或拖拽左右边缘调整时长" }}
        </span>
      </div>

      <div class="actions">
        <div class="shift-inline">
          <input
            v-model.number="shiftMs"
            type="number"
            step="50"
            class="shift-input mono"
            placeholder="±ms"
            aria-label="整轨平移毫秒数"
            @keydown.enter.prevent="applyShift"
          />
          <button
            type="button"
            class="btn outline sm"
            :disabled="!shiftMs"
            title="将所有未锁定字幕整体平移指定毫秒"
            @click="applyShift"
          >
            整轨平移
          </button>
        </div>
        <button
          type="button"
          class="btn outline sm"
          :disabled="!selectedID"
          @click="emit('split')"
        >
          在播放点拆句
        </button>
        <button
          type="button"
          class="btn outline sm"
          :disabled="!selectedID"
          @click="emit('merge')"
        >
          与下句合并
        </button>
        <button
          type="button"
          class="btn ghost sm"
          @click="collapsed = !collapsed"
        >
          {{ collapsed ? "展开时间轴" : "折叠时间轴" }}
        </button>
      </div>
    </div>

    <div v-show="!collapsed" class="timeline-lanes">
      <div class="lane-row">
        <span class="lane-label">音频波形</span>
        <div class="lane-track wave-track" @click="handleTrackClick">
          <svg
            v-if="peaks.length"
            class="wave-svg"
            :viewBox="`0 0 ${peaks.length} 24`"
            preserveAspectRatio="none"
            aria-hidden="true"
          >
            <rect
              v-for="(amp, idx) in peaks"
              :key="idx"
              :x="idx + 0.15"
              :y="12 - Math.max(1, amp * 10.5)"
              width="0.7"
              :height="Math.max(2, amp * 21)"
              :fill="(idx / peaks.length) * safeDuration <= currentTime ? '#4c50a1' : '#c7c9dc'"
            />
          </svg>
          <span v-else class="wave-placeholder muted">
            {{ loadingWave ? "正在提取音频波形…" : "波形不可用（需配置 FFmpeg）" }}
          </span>
          <div class="playhead" :style="{ left: percent(currentTime) }" aria-hidden="true" />
        </div>
      </div>
      <div class="lane-row">
        <span class="lane-label">语音区间</span>
        <div class="lane-track speech-track" @click="handleTrackClick">
          <button
            v-for="cue in cues"
            v-show="cue.speech_start_ms < safeDuration"
            :key="`sp-${cue.id}`"
            type="button"
            class="speech-marker"
            :class="{ 'is-selected': cue.id === selectedID }"
            :style="{
              left: percent(cue.speech_start_ms),
              right: percent(safeDuration - cue.speech_end_ms),
            }"
            :title="`语音基准（只读）：${cue.source_text || timecode(cue.speech_start_ms)}`"
            @click.stop="emit('select', cue.id)"
          />
          <div class="playhead" :style="{ left: percent(currentTime) }" aria-hidden="true" />
        </div>
      </div>

      <div class="lane-row">
        <span class="lane-label">字幕区间</span>
        <div class="lane-track" @click="handleTrackClick">
          <div
            v-for="cue in cues"
            v-show="cue.display_start_ms < safeDuration"
            :key="`dp-${cue.id}`"
            role="button"
            tabindex="0"
            data-cue-bar
            class="cue-bar"
            :class="{ 'is-selected': cue.id === selectedID }"
            :style="{
              left: percent(cue.display_start_ms),
              right: percent(safeDuration - cue.display_end_ms),
            }"
            :title="cue.target_text || cue.source_text || timecode(cue.display_start_ms)"
            @pointerdown="onBarPointerDown(cue, 'display', 'move', $event)"
            @pointermove="onBarPointerMove"
            @pointerup="onBarPointerUp"
            @keydown.enter.prevent="emit('select', cue.id)"
          >
            <span
              class="cue-handle left"
              @pointerdown.stop="onBarPointerDown(cue, 'display', 'start', $event)"
            />
            <span
              class="cue-handle right"
              @pointerdown.stop="onBarPointerDown(cue, 'display', 'end', $event)"
            />
          </div>
          <div class="playhead" :style="{ left: percent(currentTime) }" aria-hidden="true" />
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.timeline-dock {
  border-top: 1px solid var(--border);
  background: var(--subtle);
  padding: 10px 16px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex-shrink: 0;
}
.timeline-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.dock-title {
  font-size: 12px;
}
.drag-hint {
  font-size: 11px;
}
.shift-inline {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
input.shift-input {
  width: 78px;
  min-height: 30px;
  padding: 2px 6px;
  font-size: 12px;
}
.timeline-lanes {
  display: grid;
  gap: 6px;
}
.lane-row {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr);
  align-items: center;
  gap: 8px;
}
.lane-label {
  font-size: 11px;
  color: var(--muted);
  text-align: right;
  white-space: nowrap;
}
.lane-track {
  position: relative;
  height: 24px;
  background: #fff;
  border: 1px solid var(--border);
  border-radius: 6px;
  overflow: hidden;
  cursor: pointer;
}
.cue-bar {
  position: absolute;
  top: 3px;
  bottom: 3px;
  min-width: 8px;
  padding: 0;
  border: 1px solid #c9cae6;
  border-radius: 4px;
  background: #e7e8f8;
  cursor: grab;
  user-select: none;
  touch-action: none;
}
.cue-bar:active {
  cursor: grabbing;
}
.speech-track {
  height: 16px;
  background: #f1f1f4;
  border-color: #e4e4e7;
}
.speech-marker {
  position: absolute;
  top: 4px;
  bottom: 4px;
  min-width: 3px;
  padding: 0;
  border: 0;
  border-radius: 2px;
  background: #c5c7d2;
  cursor: pointer;
}
.speech-marker.is-selected {
  background: #8488c2;
  z-index: 2;
}
.cue-bar.is-selected {
  background: var(--accent);
  border-color: var(--accent);
  z-index: 2;
}
.cue-handle {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 6px;
  cursor: ew-resize;
}
.cue-handle.left {
  left: 0;
}
.cue-handle.right {
  right: 0;
}
.cue-handle::after {
  content: "";
  position: absolute;
  top: 4px;
  bottom: 4px;
  width: 2px;
  border-radius: 1px;
  background: rgb(76 80 161 / 0.35);
}
.cue-handle.left::after {
  left: 2px;
}
.cue-handle.right::after {
  right: 2px;
}
.cue-bar.is-selected .cue-handle::after {
  background: rgb(255 255 255 / 0.65);
}
.cue-handle:hover {
  background: rgb(255 255 255 / 0.35);
}
.wave-track {
  display: flex;
  align-items: center;
}
.wave-svg {
  width: 100%;
  height: 100%;
  display: block;
  pointer-events: none;
}
.wave-placeholder {
  width: 100%;
  text-align: center;
  font-size: 11px;
  pointer-events: none;
}
.playhead {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 2px;
  background: #d9480f;
  z-index: 3;
  pointer-events: none;
}
</style>
