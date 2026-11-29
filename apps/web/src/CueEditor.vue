<script setup lang="ts">
import type { Cue } from "./api";
import { reviews } from "./subtitles";
import UiIcon from "./UiIcon.vue";

const props = defineProps<{ cue: Cue }>();
const emit = defineEmits<{ edit: []; remove: [] }>();
const timing = [
  { key: "speech_start_ms", label: "语音开始" },
  { key: "speech_end_ms", label: "语音结束" },
  { key: "display_start_ms", label: "显示开始" },
  { key: "display_end_ms", label: "显示结束" },
] as const;
const reviewsByField = [
  { key: "source", label: "原文审核" },
  { key: "translation", label: "译文审核" },
  { key: "speaker", label: "角色审核" },
] as const;

function updateText(field: "source_text" | "target_text" | "speaker", event: Event) {
  const value = (event.target as HTMLInputElement).value;
  if (props.cue[field] === value) return;
  props.cue[field] = value;
  if (field === "source_text") {
    props.cue.review.source = "pending";
    if (props.cue.target_text) props.cue.review.translation = "stale";
  } else if (field === "target_text") {
    props.cue.review.translation = "pending";
  } else {
    props.cue.review.speaker = "pending";
  }
  emit("edit");
}
</script>

<template>
  <section class="cue-editor" aria-labelledby="edit-heading">
    <div class="section-heading">
      <h2 id="edit-heading">编辑字幕</h2>
      <button
        class="btn ghost icon-button"
        type="button"
        aria-label="移除所选字幕"
        title="移除所选字幕"
        @click="emit('remove')"
      >
        <UiIcon name="Trash" />
      </button>
    </div>
    <label
      >译文
      <textarea rows="2" :value="cue.target_text" @input="updateText('target_text', $event)" />
    </label>
    <label
      >原文
      <textarea rows="2" :value="cue.source_text" @input="updateText('source_text', $event)" />
    </label>
    <div class="field-grid">
      <label v-for="field in timing" :key="field.key"
        >{{ field.label }}（ms）
        <input
          type="number"
          min="0"
          step="1"
          :value="cue[field.key]"
          @change="
            cue[field.key] = ($event.target as HTMLInputElement).valueAsNumber;
            emit('edit');
          "
        />
      </label>
    </div>
    <div class="field-grid">
      <label>角色 <input :value="cue.speaker" @input="updateText('speaker', $event)" /></label>
      <label v-for="field in reviewsByField" :key="field.key"
        >{{ field.label }}
        <select v-model="cue.review[field.key]" @change="emit('edit')">
          <option v-for="(label, state) in reviews" :key="state" :value="state">{{ label }}</option>
        </select>
      </label>
    </div>
  </section>
</template>
