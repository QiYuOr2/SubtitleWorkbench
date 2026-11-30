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
  rangeTranscribing?: boolean;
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
}>();

const collapsed = ref(false);
const shiftMs = ref(0);
const rangeMode = ref(false);
const selectedRange = ref<{ startMs: number; endMs: number } | null>(null);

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
  if (!selectedRange.value || props.rangeTranscribing) return;
  const { startMs, endMs } = selectedRange.value;
  emit("createRange", startMs, endMs);
}

const peaks = ref<number[]>([]);
const loadingWave = ref(false);

watch(
  () => props.projectId,
  async (id) => {
    peaks.value = [];
    selectedRange.value = null;
    rangeMode.value = false;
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

// Clear selection automatically once a range transcription finishes
watch(
  () => props.rangeTranscribing,
  (running, prev) => {
    if (prev && !running) {
      selectedRange.value = null;
      rangeMode.value = false;
    }
  },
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
    // Keep selectedRange highlighted and seek to start so the user can preview or confirm transcription
    emit("seek", sel.startMs);
  } else {
    selectedRange.value = null;
    if (sel) emit("seek", sel.startMs);
  }
}

function onBarPointerDown(
  cue: Cue,
  track: "speech" | "display",
  mode: "move" | "start" | "end",
  event: PointerEvent,
) {
  if (rangeMode.value || event.shiftKey) return;
  const bar = (event.currentTarget as HTMLElement).closest<HTMLElement>("[data-cue-bar]");
  const trackEl = bar?.closest<HTMLElement>("[data-lane-track]");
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
  <section
    class="border-t border-line bg-subtle px-4 pt-2.5 pb-3 flex flex-col gap-2 shrink-0"
    aria-label="双轨时间轴"
  >
    <div class="flex items-center justify-between gap-2 flex-wrap">
      <div class="actions-row">
        <strong class="text-12px font-semibold">双轨时间轴</strong>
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
        <span class="text-muted tabular-nums text-11px">
          {{ dragLabel || "拖动字幕块调时间；点「框选识别」或按住 Shift 拖拽可补录漏句" }}
        </span>
      </div>

      <div class="actions-row">
        <button
          type="button"
          class="btn btn-outline btn-sm"
          :class="{ 'btn-active': rangeMode || !!selectedRange }"
          :aria-pressed="rangeMode"
          :disabled="rangeTranscribing"
          title="在时间轴上拖拽框选一段区间，确认后自动识别并生成字幕"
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
      v-if="rangeMode || selectedRange || rangeTranscribing"
      class="flex items-center justify-between gap-2 flex-wrap px-3 py-1.5 rounded-6px bg-accent-subtle text-accent text-12px"
      role="status"
    >
      <template v-if="rangeTranscribing">
        <span class="font-medium">
          正在识别所选区间
          <span v-if="selectedRange" class="tabular-nums">
            {{ timecode(selectedRange.startMs) }} → {{ timecode(selectedRange.endMs) }}
          </span>
          （已关闭 VAD 过滤），请稍候…
        </span>
      </template>
      <template v-else-if="selectedRange && selectedRange.endMs - selectedRange.startMs >= 150">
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
            @click="confirmTranscribeRange"
          >
            识别并生成字幕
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
        <span>请在下方任意轨道上按住鼠标左键拖动，框选需要补录识别的音频片段。</span>
      </template>
    </div>

    <div v-show="!collapsed" class="grid gap-1.5">
      <!-- Waveform -->
      <div class="grid grid-cols-[56px_minmax(0,1fr)] items-center gap-2">
        <span class="text-11px text-muted text-right whitespace-nowrap">音频波形</span>
        <div
          data-lane-track
          class="relative h-6 bg-white border rounded-6px overflow-hidden flex items-center select-none"
          :class="rangeMode ? 'cursor-crosshair border-accent/60' : 'cursor-pointer border-line'"
          @pointerdown="onTrackPointerDown"
          @pointermove="onTrackPointerMove"
          @pointerup="onTrackPointerUp"
        >
          <svg
            v-if="peaks.length"
            class="size-full block pointer-events-none"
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
      </div>

      <!-- Speech Reference Track (Read-only) -->
      <div class="grid grid-cols-[56px_minmax(0,1fr)] items-center gap-2">
        <span class="text-11px text-muted text-right whitespace-nowrap">语音区间</span>
        <div
          data-lane-track
          class="relative h-4 bg-[#f1f1f4] border rounded-6px overflow-hidden select-none"
          :class="rangeMode ? 'cursor-crosshair border-accent/60' : 'cursor-pointer border-[#e4e4e7]'"
          @pointerdown="onTrackPointerDown"
          @pointermove="onTrackPointerMove"
          @pointerup="onTrackPointerUp"
        >
          <button
            v-for="cue in cues"
            v-show="cue.speech_start_ms < safeDuration"
            :key="`sp-${cue.id}`"
            type="button"
            class="absolute inset-y-1 min-w-0.75 p-0 border-0 rounded-2px cursor-pointer"
            :class="cue.id === selectedID ? 'bg-[#8488c2] z-2' : 'bg-[#c5c7d2]'"
            :style="{
              left: percent(cue.speech_start_ms),
              right: percent(safeDuration - cue.speech_end_ms),
            }"
            :title="`语音基准（只读）：${cue.source_text || timecode(cue.speech_start_ms)}`"
            @click.stop="emit('select', cue.id)"
          />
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

      <!-- Editable Subtitle Display Track -->
      <div class="grid grid-cols-[56px_minmax(0,1fr)] items-center gap-2">
        <span class="text-11px text-muted text-right whitespace-nowrap">字幕区间</span>
        <div
          data-lane-track
          class="relative h-6 bg-white border rounded-6px overflow-hidden select-none"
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
            class="absolute inset-y-0.75 min-w-2 p-0 rounded-4px border cursor-grab active:cursor-grabbing select-none touch-none"
            :class="
              cue.id === selectedID
                ? 'bg-accent border-accent z-2'
                : 'bg-[#e7e8f8] border-[#c9cae6]'
            "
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
              class="absolute inset-y-0 left-0 w-1.5 cursor-ew-resize hover:bg-white/35 after:content-empty after:absolute after:inset-y-1 after:left-0.5 after:w-0.5 after:rounded-1px"
              :class="cue.id === selectedID ? 'after:bg-white/65' : 'after:bg-accent/35'"
              @pointerdown.stop="onBarPointerDown(cue, 'display', 'start', $event)"
            />
            <span
              class="absolute inset-y-0 right-0 w-1.5 cursor-ew-resize hover:bg-white/35 after:content-empty after:absolute after:inset-y-1 after:right-0.5 after:w-0.5 after:rounded-1px"
              :class="cue.id === selectedID ? 'after:bg-white/65' : 'after:bg-accent/35'"
              @pointerdown.stop="onBarPointerDown(cue, 'display', 'end', $event)"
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
  </section>
</template>
