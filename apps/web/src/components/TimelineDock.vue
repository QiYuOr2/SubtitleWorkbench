<script setup lang="ts">
import { computed, ref } from "vue";
import type { Cue } from "../api";
import { timecode, type TimingMode } from "../subtitles";

const props = defineProps<{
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
}>();

const collapsed = ref(false);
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
  if (target.closest("[data-cue-bar]")) return;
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

  dragLabel.value = `${drag.track === "speech" ? "语音" : "显示"}：${timecode(nextStart)} → ${timecode(nextEnd)}（${((nextEnd - nextStart) / 1000).toFixed(2)}s）`;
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
          {{ dragLabel || "可拖动字幕块平移，或拖拽左右边缘调整时长" }}
        </span>
      </div>

      <div class="actions">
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
        <span class="lane-label">语音区间</span>
        <div class="lane-track" @click="handleTrackClick">
          <div
            v-for="cue in cues"
            v-show="cue.speech_start_ms < safeDuration"
            :key="`sp-${cue.id}`"
            role="button"
            tabindex="0"
            data-cue-bar
            class="cue-bar speech"
            :class="{ 'is-selected': cue.id === selectedID }"
            :style="{
              left: percent(cue.speech_start_ms),
              right: percent(safeDuration - cue.speech_end_ms),
            }"
            :title="cue.source_text || timecode(cue.speech_start_ms)"
            @pointerdown="onBarPointerDown(cue, 'speech', 'move', $event)"
            @pointermove="onBarPointerMove"
            @pointerup="onBarPointerUp"
            @keydown.enter.prevent="emit('select', cue.id)"
          >
            <span
              class="cue-handle left"
              @pointerdown.stop="onBarPointerDown(cue, 'speech', 'start', $event)"
            />
            <span
              class="cue-handle right"
              @pointerdown.stop="onBarPointerDown(cue, 'speech', 'end', $event)"
            />
          </div>
          <div class="playhead" :style="{ left: percent(currentTime) }" aria-hidden="true" />
        </div>
      </div>

      <div class="lane-row">
        <span class="lane-label">显示区间</span>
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
.cue-bar.speech {
  background: #ececef;
  border-color: #d4d4d8;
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
.cue-handle:hover {
  background: rgb(255 255 255 / 0.35);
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
