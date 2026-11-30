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
  split: [];
  merge: [];
}>();

const collapsed = ref(false);
const safeDuration = computed(() => Math.max(1, props.duration));

function percent(ms: number) {
  return `${(Math.max(0, Math.min(ms, safeDuration.value)) / safeDuration.value) * 100}%`;
}

function handleTrackClick(event: MouseEvent) {
  const target = event.target as HTMLElement;
  if (target.closest("button")) return;
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
  const ratio = Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width));
  emit("seek", Math.round(ratio * safeDuration.value));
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
          <button
            v-for="cue in cues"
            v-show="cue.speech_start_ms < safeDuration"
            :key="`sp-${cue.id}`"
            type="button"
            class="cue-bar speech"
            :class="{ 'is-selected': cue.id === selectedID }"
            :style="{
              left: percent(cue.speech_start_ms),
              right: percent(safeDuration - cue.speech_end_ms),
            }"
            :title="cue.source_text || timecode(cue.speech_start_ms)"
            @click.stop="emit('select', cue.id)"
          />
          <div class="playhead" :style="{ left: percent(currentTime) }" aria-hidden="true" />
        </div>
      </div>

      <div class="lane-row">
        <span class="lane-label">显示区间</span>
        <div class="lane-track" @click="handleTrackClick">
          <button
            v-for="cue in cues"
            v-show="cue.display_start_ms < safeDuration"
            :key="`dp-${cue.id}`"
            type="button"
            class="cue-bar"
            :class="{ 'is-selected': cue.id === selectedID }"
            :style="{
              left: percent(cue.display_start_ms),
              right: percent(safeDuration - cue.display_end_ms),
            }"
            :title="cue.target_text || cue.source_text || timecode(cue.display_start_ms)"
            @click.stop="emit('select', cue.id)"
          />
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
  min-width: 4px;
  padding: 0;
  border: 1px solid #c9cae6;
  border-radius: 4px;
  background: #e7e8f8;
  cursor: pointer;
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
