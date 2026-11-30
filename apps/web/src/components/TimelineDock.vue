<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { api } from "../api";
import type { Cue } from "../api";
import { timecode, type TimingMode } from "../subtitles";
import ContextMenu, { type ContextMenuItem } from "./ContextMenu.vue";

const props = defineProps<{
  projectId: string;
  cues: Cue[];
  duration: number;
  currentTime: number;
  selectedID: string;
  timingMode: TimingMode;
  hasActiveJob?: boolean;
  recentCueIds?: string[];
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
  createRange: [startMs: number, endMs: number];
  createBlankRange: [startMs: number, endMs: number];
  deleteCue: [id: string];
  retranscribeCue: [cue: Cue];
}>();

const collapsed = ref(false);
const shiftMs = ref(0);
const zoom = ref(1);
const MIN_ZOOM = 1;
const MAX_ZOOM = 12;
const scrollViewport = ref<HTMLDivElement>();
const waveCanvas = ref<HTMLCanvasElement>();
const canvasOffsetPx = ref(0);
const rangeMode = ref(false);
const selectedRange = ref<{ startMs: number; endMs: number } | null>(null);
const menu = ref<{ open: boolean; x: number; y: number; cue: Cue | null }>({
  open: false,
  x: 0,
  y: 0,
  cue: null,
});

const recentSet = computed(() => new Set(props.recentCueIds ?? []));

const menuItems = computed<ContextMenuItem[]>(() => {
  const target = menu.value.cue;
  if (!target) return [];
  return [
    {
      label: "本段重新识别",
      disabled: !!props.hasActiveJob,
      action: () => emit("retranscribeCue", target),
    },
    {
      label: "删除该字幕",
      danger: true,
      action: () => emit("deleteCue", target.id),
    },
  ];
});

function openCueMenu(cue: Cue, event: MouseEvent) {
  emit("select", cue.id);
  menu.value = { open: true, x: event.clientX, y: event.clientY, cue };
}

function applyShift() {
  if (!Number.isFinite(shiftMs.value) || shiftMs.value === 0) return;
  emit("shiftAll", Math.round(shiftMs.value));
  shiftMs.value = 0;
}

function toggleRangeMode() {
  rangeMode.value = !rangeMode.value;
  if (!rangeMode.value) {
    selectedRange.value = null;
  }
}

function clearRange() {
  selectedRange.value = null;
  rangeMode.value = false;
}

function confirmTranscribeRange() {
  if (!selectedRange.value || props.hasActiveJob) return;
  const { startMs, endMs } = selectedRange.value;
  selectedRange.value = null;
  rangeMode.value = false;
  emit("createRange", startMs, endMs);
}

function confirmBlankRange() {
  if (!selectedRange.value) return;
  const { startMs, endMs } = selectedRange.value;
  selectedRange.value = null;
  rangeMode.value = false;
  emit("createBlankRange", startMs, endMs);
}

function setZoomAnchored(nextZoom: number, clientX?: number) {
  const clamped = Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, Math.round(nextZoom * 10) / 10));
  if (clamped === zoom.value) return;
  const vp = scrollViewport.value;
  if (!vp) {
    zoom.value = clamped;
    return;
  }
  const rect = vp.getBoundingClientRect();
  const pointerOffset = clientX !== undefined ? clientX - rect.left : rect.width / 2;
  const ratio = (vp.scrollLeft + pointerOffset) / Math.max(1, vp.scrollWidth);
  zoom.value = clamped;
  void nextTick(() => {
    if (!scrollViewport.value) return;
    scrollViewport.value.scrollLeft = Math.max(0, ratio * scrollViewport.value.scrollWidth - pointerOffset);
  });
}

function handleViewportWheel(event: WheelEvent) {
  if (event.ctrlKey || event.metaKey) {
    event.preventDefault();
    const factor = event.deltaY < 0 ? 1.25 : 0.8;
    setZoomAnchored(zoom.value * factor, event.clientX);
    return;
  }
  if (zoom.value > 1 && Math.abs(event.deltaY) > Math.abs(event.deltaX) && scrollViewport.value) {
    event.preventDefault();
    scrollViewport.value.scrollLeft += event.deltaY;
  }
}

const peaks = ref<number[]>([]);
const loadingWave = ref(false);

watch(
  () => props.projectId,
  async (id) => {
    peaks.value = [];
    selectedRange.value = null;
    rangeMode.value = false;
    zoom.value = 1;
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


let resizeObserver: ResizeObserver | null = null;

function drawWaveform() {
  const canvas = waveCanvas.value;
  const vp = scrollViewport.value;
  const data = peaks.value;
  if (!canvas || !vp || !data.length) return;

  const vpWidth = Math.max(1, Math.floor(vp.clientWidth));
  const vpHeight = 28;
  const totalWidth = Math.max(vpWidth, vp.scrollWidth);
  const scrollLeft = vp.scrollLeft;
  canvasOffsetPx.value = scrollLeft;

  const dpr = window.devicePixelRatio || 1;
  const targetW = Math.round(vpWidth * dpr);
  const targetH = Math.round(vpHeight * dpr);
  if (canvas.width !== targetW || canvas.height !== targetH) {
    canvas.width = targetW;
    canvas.height = targetH;
  }
  canvas.style.width = `${vpWidth}px`;
  canvas.style.height = `${vpHeight}px`;

  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, vpWidth, vpHeight);

  const barPitch = 3;
  const barW = 2;
  const numBars = Math.max(1, Math.floor(vpWidth / barPitch));
  const startRatio = scrollLeft / totalWidth;
  const spanRatio = vpWidth / totalWidth;
  const playRatio = props.currentTime / safeDuration.value;

  for (let i = 0; i < numBars; i++) {
    const r0 = startRatio + (i / numBars) * spanRatio;
    const r1 = startRatio + ((i + 1) / numBars) * spanRatio;
    const idx0 = Math.max(0, Math.min(data.length - 1, Math.floor(r0 * data.length)));
    const idx1 = Math.max(idx0 + 1, Math.min(data.length, Math.ceil(r1 * data.length)));
    let peak = 0;
    for (let j = idx0; j < idx1; j++) {
      if (data[j] > peak) peak = data[j];
    }
    const h = Math.max(2, peak * (vpHeight - 4));
    const y = (vpHeight - h) / 2;
    ctx.fillStyle = r0 <= playRatio ? "#4c50a1" : "#c7c9dc";
    ctx.fillRect(i * barPitch, y, barW, h);
  }
}

onMounted(() => {
  if (scrollViewport.value && typeof ResizeObserver !== "undefined") {
    resizeObserver = new ResizeObserver(() => drawWaveform());
    resizeObserver.observe(scrollViewport.value);
  }
  void nextTick(drawWaveform);
});

onBeforeUnmount(() => {
  resizeObserver?.disconnect();
});

watch([peaks, zoom, () => props.currentTime, collapsed], () => {
  void nextTick(drawWaveform);
});

const dragLabel = ref("");
const safeDuration = computed(() => Math.max(1, props.duration));

// Dynamic time ruler ticks scaled to current zoom
const rulerTicks = computed(() => {
  const visibleMs = safeDuration.value / zoom.value;
  const candidates = [500, 1000, 2000, 5000, 10000, 15000, 30000, 60000, 120000, 300000];
  const targetCount = 8;
  const step = candidates.find((c) => visibleMs / c <= targetCount) ?? 300000;
  const ticks: { ms: number; label: string }[] = [];
  for (let ms = 0; ms <= safeDuration.value; ms += step) {
    ticks.push({ ms, label: timecode(ms, step < 1000) });
  }
  return ticks;
});

// Keep playhead in view when zoomed in
watch(
  () => props.currentTime,
  (ms) => {
    if (zoom.value <= 1 || drag || rangeDrag) return;
    const vp = scrollViewport.value;
    if (!vp) return;
    const x = (ms / safeDuration.value) * vp.scrollWidth;
    const margin = 40;
    if (x < vp.scrollLeft + margin || x > vp.scrollLeft + vp.clientWidth - margin) {
      vp.scrollLeft = Math.max(0, x - vp.clientWidth * 0.3);
    }
  },
);

interface DragState {
  id: string;
  mode: "move" | "start" | "end";
  originX: number;
  trackWidth: number;
  initStart: number;
  initEnd: number;
  moved: boolean;
}

interface RangeSelectState {
  left: number;
  width: number;
  anchorMs: number;
  moved: boolean;
}

let drag: DragState | null = null;
let rangeDrag: RangeSelectState | null = null;
const MIN_DURATION_MS = 100;

function percent(ms: number) {
  return `${(Math.max(0, Math.min(ms, safeDuration.value)) / safeDuration.value) * 100}%`;
}

function clientXToMs(clientX: number, rectLeft: number, rectWidth: number) {
  const ratio = Math.max(0, Math.min(1, (clientX - rectLeft) / Math.max(1, rectWidth)));
  return Math.round(ratio * safeDuration.value);
}

function onTrackPointerDown(event: PointerEvent) {
  if (event.button !== 0) return;
  const target = event.target as HTMLElement;
  if (!rangeMode.value && !event.shiftKey && (target.closest("[data-cue-bar]") || target.closest("button"))) {
    return;
  }
  const trackEl = event.currentTarget as HTMLElement;
  const rect = trackEl.getBoundingClientRect();
  const anchorMs = clientXToMs(event.clientX, rect.left, rect.width);

  if (rangeMode.value || event.shiftKey) {
    rangeDrag = { left: rect.left, width: rect.width, anchorMs, moved: false };
    selectedRange.value = { startMs: anchorMs, endMs: anchorMs };
    trackEl.setPointerCapture(event.pointerId);
    event.preventDefault();
    return;
  }
  emit("seek", anchorMs);
}

function onTrackPointerMove(event: PointerEvent) {
  if (!rangeDrag) return;
  const curMs = clientXToMs(event.clientX, rangeDrag.left, rangeDrag.width);
  const s = Math.min(rangeDrag.anchorMs, curMs);
  const e = Math.max(rangeDrag.anchorMs, curMs);
  if (e - s >= 80) rangeDrag.moved = true;
  selectedRange.value = { startMs: s, endMs: e };
  dragLabel.value = `框选区间：${timecode(s)} → ${timecode(e)}（${((e - s) / 1000).toFixed(2)}s）`;
}

function onTrackPointerUp() {
  if (!rangeDrag) return;
  const finished = rangeDrag;
  const sel = selectedRange.value;
  rangeDrag = null;
  dragLabel.value = "";
  if (finished.moved && sel && sel.endMs - sel.startMs >= 150) {
    emit("seek", sel.startMs);
  } else {
    selectedRange.value = null;
    if (sel) emit("seek", sel.startMs);
  }
}

function onBarPointerDown(
  cue: Cue,
  mode: "move" | "start" | "end",
  event: PointerEvent,
) {
  if (event.button !== 0 || rangeMode.value || event.shiftKey) return;
  const bar = (event.currentTarget as HTMLElement).closest<HTMLElement>("[data-cue-bar]");
  const trackEl = bar?.closest<HTMLElement>("[data-lane-track]");
  if (!bar || !trackEl) return;
  drag = {
    id: cue.id,
    mode,
    originX: event.clientX,
    trackWidth: Math.max(1, trackEl.getBoundingClientRect().width),
    initStart: cue.display_start_ms,
    initEnd: cue.display_end_ms,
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

  dragLabel.value = `字幕：${timecode(nextStart)} → ${timecode(nextEnd)}（${((nextEnd - nextStart) / 1000).toFixed(2)}s）`;
  emit("updateCueTiming", drag.id, { display_start_ms: nextStart, display_end_ms: nextEnd }, firstMove);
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
  <section
    class="border-t border-line bg-subtle px-4 pt-2.5 pb-3 flex flex-col gap-2 shrink-0"
    aria-label="时间轴"
  >
    <div class="flex items-center justify-between gap-2 flex-wrap">
      <div class="actions-row">
        <strong class="text-12px font-semibold">时间轴</strong>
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

        <!-- Zoom controls -->
        <div class="inline-flex items-center gap-0.5 rounded-6px border border-line bg-white px-1 h-7.5" title="缩放时间轴（也可在轨道上 Ctrl + 滚轮缩放）">
          <button
            type="button"
            class="border-0 bg-transparent px-1.5 h-6 rounded text-13px text-ink cursor-pointer hover:bg-subtle disabled:opacity-35 disabled:cursor-default"
            aria-label="缩小时间轴"
            :disabled="zoom <= MIN_ZOOM"
            @click="setZoomAnchored(zoom / 1.4)"
          >
            −
          </button>
          <button
            type="button"
            class="border-0 bg-transparent px-1.5 h-6 rounded text-11px tabular-nums text-muted cursor-pointer hover:bg-subtle hover:text-ink"
            title="点击重置为 1.0×"
            @click="setZoomAnchored(1)"
          >
            {{ zoom.toFixed(1) }}×
          </button>
          <button
            type="button"
            class="border-0 bg-transparent px-1.5 h-6 rounded text-13px text-ink cursor-pointer hover:bg-subtle disabled:opacity-35 disabled:cursor-default"
            aria-label="放大时间轴"
            :disabled="zoom >= MAX_ZOOM"
            @click="setZoomAnchored(zoom * 1.4)"
          >
            +
          </button>
        </div>

        <span class="text-muted tabular-nums text-11px">
          {{ dragLabel || "Ctrl+滚轮缩放；右键字幕块可重识别/删除" }}
        </span>
      </div>

      <div class="actions-row">
        <button
          type="button"
          class="btn btn-outline btn-sm"
          :class="{ 'btn-active': rangeMode || !!selectedRange }"
          :aria-pressed="rangeMode"
          :disabled="hasActiveJob"
          title="在时间轴上拖拽框选一段区间，确认后自动分段识别并生成字幕"
          @click="toggleRangeMode"
        >
          {{ rangeMode ? "退出框选" : "框选识别" }}
        </button>
        <div class="inline-flex items-center gap-1">
          <div class="fig-num w-23 bg-white border-line" title="整轨平移毫秒数（正数延后，负数提前）">
            <input
              v-model.number="shiftMs"
              type="number"
              step="50"
              class="fig-num-input"
              placeholder="±0"
              aria-label="整轨平移毫秒数"
              @keydown.enter.prevent="applyShift"
            />
            <span class="text-11px text-muted select-none shrink-0">ms</span>
          </div>
          <button
            type="button"
            class="btn btn-outline btn-sm"
            :disabled="!shiftMs"
            title="将所有未锁定字幕整体平移指定毫秒"
            @click="applyShift"
          >
            整轨平移
          </button>
        </div>
        <button
          type="button"
          class="btn btn-outline btn-sm"
          :disabled="!selectedID"
          @click="emit('split')"
        >
          在播放点拆句
        </button>
        <button
          type="button"
          class="btn btn-outline btn-sm"
          :disabled="!selectedID"
          @click="emit('merge')"
        >
          与下句合并
        </button>
        <button
          type="button"
          class="btn btn-ghost btn-sm"
          @click="collapsed = !collapsed"
        >
          {{ collapsed ? "展开时间轴" : "折叠时间轴" }}
        </button>
      </div>
    </div>

    <!-- Guided range-selection action bar -->
    <div
      v-if="rangeMode || selectedRange"
      class="flex items-center justify-between gap-2 flex-wrap px-3 py-1.5 rounded-6px bg-accent-subtle text-accent text-12px"
      role="status"
    >
      <template v-if="selectedRange && selectedRange.endMs - selectedRange.startMs >= 150">
        <span class="tabular-nums">
          已框选区间：<strong>{{ timecode(selectedRange.startMs) }} → {{ timecode(selectedRange.endMs) }}</strong>
          （{{ ((selectedRange.endMs - selectedRange.startMs) / 1000).toFixed(2) }}s，可继续拖拽重选）
        </span>
        <div class="actions-row">
          <button
            type="button"
            class="btn btn-outline btn-sm"
            @click="emit('seek', selectedRange.startMs)"
          >
            定位起点
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="hasActiveJob"
            @click="confirmTranscribeRange"
          >
            识别并自动分段
          </button>
          <button
            type="button"
            class="btn btn-outline btn-sm"
            title="背景音太吵识别不出时，直接在该区间建空白字幕手动输入"
            @click="confirmBlankRange"
          >
            直接建空白字幕
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            @click="clearRange"
          >
            清除
          </button>
        </div>
      </template>
      <template v-else>
        <span>请在下方音频波形或字幕轨上按住鼠标左键拖动，框选需要补录识别的音频片段。</span>
      </template>
    </div>

    <!-- Synchronized zoomable timeline viewport -->
    <div v-show="!collapsed" class="grid grid-cols-[56px_minmax(0,1fr)] gap-2 items-start">
      <!-- Left fixed track labels -->
      <div class="grid gap-1.5 select-none">
        <span class="h-4.5 flex items-center justify-end text-10px text-muted">时间</span>
        <span class="h-7 flex items-center justify-end text-11px text-muted whitespace-nowrap">音频波形</span>
        <span class="h-11 flex items-center justify-end text-11px text-muted whitespace-nowrap">字幕区间</span>
      </div>

      <!-- Right horizontally scrollable & zoomable lanes -->
      <div
        ref="scrollViewport"
        class="min-w-0 overflow-x-auto pb-0.5"
        @wheel="handleViewportWheel"
        @scroll="drawWaveform"
      >
        <div class="grid gap-1.5" :style="{ width: `${zoom * 100}%`, minWidth: '100%' }">
          <!-- Time Ruler -->
          <div
            data-lane-track
            class="relative h-4.5 border-b border-line select-none cursor-pointer"
            @pointerdown="onTrackPointerDown"
            @pointermove="onTrackPointerMove"
            @pointerup="onTrackPointerUp"
          >
            <div
              v-for="tick in rulerTicks"
              :key="tick.ms"
              class="absolute top-0 bottom-0 border-l border-field/80 pl-1 text-10px leading-4 text-muted tabular-nums pointer-events-none whitespace-nowrap"
              :style="{ left: percent(tick.ms) }"
            >
              {{ tick.label }}
            </div>
            <div
              class="absolute inset-y-0 w-0.5 bg-[#d9480f] z-3 pointer-events-none"
              :style="{ left: percent(currentTime) }"
              aria-hidden="true"
            />
          </div>

          <!-- Compact Waveform (28px) -->
          <div
            data-lane-track
            class="relative h-7 bg-white border rounded-6px overflow-hidden flex items-center select-none"
            :class="rangeMode ? 'cursor-crosshair border-accent/60' : 'cursor-pointer border-line'"
            @pointerdown="onTrackPointerDown"
            @pointermove="onTrackPointerMove"
            @pointerup="onTrackPointerUp"
          >
            <canvas
              v-if="peaks.length"
              ref="waveCanvas"
              class="absolute top-0 bottom-0 block pointer-events-none"
              :style="{ left: `${canvasOffsetPx}px` }"
              aria-hidden="true"
            />
            <span v-else class="w-full text-center text-11px text-muted pointer-events-none">
              {{ loadingWave ? "正在提取音频波形…" : "波形不可用（需配置 FFmpeg）" }}
            </span>
            <div
              v-if="selectedRange && selectedRange.endMs > selectedRange.startMs"
              class="absolute inset-y-0 bg-accent/24 border-x-2 border-accent z-2 pointer-events-none"
              :style="{ left: percent(selectedRange.startMs), right: percent(safeDuration - selectedRange.endMs) }"
            />
            <div
              class="absolute inset-y-0 w-0.5 bg-[#d9480f] z-3 pointer-events-none"
              :style="{ left: percent(currentTime) }"
              aria-hidden="true"
            />
          </div>

          <!-- Spacious Editable Subtitle Track (44px) -->
          <div
            data-lane-track
            class="relative h-11 bg-white border rounded-6px overflow-hidden select-none"
            :class="rangeMode ? 'cursor-crosshair border-accent/60' : 'cursor-pointer border-line'"
            @pointerdown="onTrackPointerDown"
            @pointermove="onTrackPointerMove"
            @pointerup="onTrackPointerUp"
          >
            <div
              v-for="cue in cues"
              v-show="cue.display_start_ms < safeDuration"
              :key="`dp-${cue.id}`"
              role="button"
              tabindex="0"
              data-cue-bar
              class="absolute inset-y-1 min-w-2 px-1.5 rounded-4px border flex items-center overflow-hidden cursor-grab active:cursor-grabbing select-none touch-none"
              :class="
                cue.id === selectedID
                  ? 'bg-accent border-accent text-white z-2'
                  : recentSet.has(cue.id)
                    ? 'bg-ok-bg border-[#5bb982] text-ok-ink z-1'
                    : 'bg-[#e7e8f8] border-[#c9cae6] text-ink'
              "
              :style="{
                left: percent(cue.display_start_ms),
                right: percent(safeDuration - cue.display_end_ms),
              }"
              :title="`${cue.target_text || cue.source_text || timecode(cue.display_start_ms)}（右键可重识别或删除）`"
              @pointerdown="onBarPointerDown(cue, 'move', $event)"
              @pointermove="onBarPointerMove"
              @pointerup="onBarPointerUp"
              @contextmenu.prevent.stop="openCueMenu(cue, $event)"
              @keydown.enter.prevent="emit('select', cue.id)"
            >
              <span class="text-11px leading-none truncate pointer-events-none">
                {{ cue.target_text || cue.source_text }}
              </span>
              <span
                class="absolute inset-y-0 left-0 w-1.5 cursor-ew-resize hover:bg-white/35 after:content-empty after:absolute after:inset-y-1.5 after:left-0.5 after:w-0.5 after:rounded-1px"
                :class="cue.id === selectedID ? 'after:bg-white/65' : 'after:bg-accent/35'"
                @pointerdown.stop="onBarPointerDown(cue, 'start', $event)"
              />
              <span
                class="absolute inset-y-0 right-0 w-1.5 cursor-ew-resize hover:bg-white/35 after:content-empty after:absolute after:inset-y-1.5 after:right-0.5 after:w-0.5 after:rounded-1px"
                :class="cue.id === selectedID ? 'after:bg-white/65' : 'after:bg-accent/35'"
                @pointerdown.stop="onBarPointerDown(cue, 'end', $event)"
              />
            </div>
            <div
              v-if="selectedRange && selectedRange.endMs > selectedRange.startMs"
              class="absolute inset-y-0 bg-accent/24 border-x-2 border-accent z-2 pointer-events-none"
              :style="{ left: percent(selectedRange.startMs), right: percent(safeDuration - selectedRange.endMs) }"
            />
            <div
              class="absolute inset-y-0 w-0.5 bg-[#d9480f] z-3 pointer-events-none"
              :style="{ left: percent(currentTime) }"
              aria-hidden="true"
            />
          </div>
        </div>
      </div>
    </div>

    <ContextMenu
      :open="menu.open"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems"
      @close="menu.open = false"
    />
  </section>
</template>
