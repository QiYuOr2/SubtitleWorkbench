<script setup lang="ts">
import type { Cue, ReviewState, SpeakerProfile } from "../api";
import { reviews } from "../subtitles";
import UiIcon from "../UiIcon.vue";
import { formatShortcutLabel } from "../shortcuts";
import InfoTip from "./InfoTip.vue";

const props = defineProps<{
  cue: Cue;
  speakers: SpeakerProfile[];
  hasPrev: boolean;
  hasNext: boolean;
  prevShortcut: string;
  nextShortcut: string;
}>();
const emit = defineEmits<{
  update: [patch: Partial<Cue>];
  remove: [];
  prev: [];
  next: [];
}>();

const timing = [
  { key: "speech_start_ms", label: "语音起点" },
  { key: "speech_end_ms", label: "语音终点" },
  { key: "display_start_ms", label: "字幕起点" },
  { key: "display_end_ms", label: "字幕终点" },
] as const;

const reviewsByField = [
  { key: "source", label: "原文审核" },
  { key: "translation", label: "译文审核" },
  { key: "speaker", label: "角色审核" },
] as const;

function updateText(field: "source_text" | "target_text" | "speaker", event: Event) {
  const value = (event.target as HTMLInputElement | HTMLTextAreaElement).value;
  if (props.cue[field] === value) return;
  const nextReview = { ...props.cue.review };
  if (field === "source_text") {
    nextReview.source = "pending";
    if (props.cue.target_text) nextReview.translation = "stale";
  } else if (field === "target_text") {
    nextReview.translation = "pending";
  } else {
    nextReview.speaker = "pending";
  }
  emit("update", { [field]: value, review: nextReview });
}

function updateTiming(
  key: "speech_start_ms" | "speech_end_ms" | "display_start_ms" | "display_end_ms",
  event: Event,
) {
  const input = event.target as HTMLInputElement;
  const parsed = input.valueAsNumber;
  if (!Number.isFinite(parsed) || parsed < 0) {
    input.value = String(props.cue[key]);
    return;
  }
  const rounded = Math.round(parsed);
  if (rounded === props.cue[key]) return;
  emit("update", { [key]: rounded });
}

function updateReview(key: "source" | "translation" | "speaker", event: Event) {
  const value = (event.target as HTMLSelectElement).value as ReviewState;
  emit("update", { review: { ...props.cue.review, [key]: value } });
}
</script>

<template>
  <section class="cue-editor" aria-labelledby="edit-heading">
    <div class="section-heading">
      <h2 id="edit-heading" class="editor-title">编辑字幕</h2>
      <div class="actions">
        <button
          class="btn outline sm"
          type="button"
          :disabled="!hasPrev"
          :title="`上一句 (${formatShortcutLabel(prevShortcut)})`"
          @click="emit('prev')"
        >
          上一句
        </button>
        <button
          class="btn outline sm"
          type="button"
          :disabled="!hasNext"
          :title="`下一句 (${formatShortcutLabel(nextShortcut)})`"
          @click="emit('next')"
        >
          下一句 <span class="muted mono kbd-hint">{{ formatShortcutLabel(nextShortcut) }}</span>
        </button>
        <button
          class="btn outline sm"
          :class="{ active: cue.locked }"
          type="button"
          @click="emit('update', { locked: !cue.locked })"
        >
          {{ cue.locked ? "取消锁定时间" : "锁定时间" }}
        </button>
        <button
          class="btn ghost sm icon-button"
          type="button"
          aria-label="移除所选字幕"
          title="移除所选字幕"
          @click="emit('remove')"
        >
          <UiIcon name="Trash" />
        </button>
      </div>
    </div>

    <label>
      <span class="label-inline">译文 <InfoTip text="中文主字幕" /></span>
      <textarea rows="2" :value="cue.target_text" @input="updateText('target_text', $event)" />
    </label>
    <label>
      <span class="label-inline">原文 <InfoTip text="日文副字幕；修改原文后未同步修改的译文将自动标为「可能过期」" /></span>
      <textarea rows="2" :value="cue.source_text" @input="updateText('source_text', $event)" />
    </label>

    <div class="timing-grid">
      <label v-for="field in timing" :key="field.key">
        {{ field.label }}（ms）
        <input
          class="mono"
          type="number"
          min="0"
          step="1"
          :value="cue[field.key]"
          @change="updateTiming(field.key, $event)"
        />
      </label>
    </div>

    <div class="field-grid">
      <label>
        角色
        <select :value="cue.speaker" @change="updateText('speaker', $event)">
          <option value="">未指定</option>
          <option v-for="sp in speakers" :key="sp.id" :value="sp.id">
            {{ sp.zh_name || sp.id }}{{ sp.ja_name && sp.ja_name !== sp.zh_name ? ` / ${sp.ja_name}` : "" }}
          </option>
          <option
            v-if="cue.speaker && !speakers.some((sp) => sp.id === cue.speaker)"
            :value="cue.speaker"
          >
            {{ cue.speaker }}
          </option>
        </select>
      </label>
      <label v-for="field in reviewsByField" :key="field.key">
        {{ field.label }}
        <select :value="cue.review[field.key]" @change="updateReview(field.key, $event)">
          <option v-for="(label, state) in reviews" :key="state" :value="state">
            {{ label }}
          </option>
        </select>
      </label>
    </div>
  </section>
</template>

<style scoped>
.cue-editor {
  padding-top: 4px;
  display: grid;
  gap: 10px;
}
.editor-title {
  font-size: 14px;
}
.kbd-hint {
  font-size: 11px;
}
.timing-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}
@media (max-width: 640px) {
  .timing-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
