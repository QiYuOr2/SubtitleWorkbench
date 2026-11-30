<script setup lang="ts">
import { ref } from "vue";
import { api, type Cue, type SpeakerProfile } from "../api";
import { formatShortcutLabel } from "../shortcuts";
import InfoTip from "./InfoTip.vue";
import UiIcon from "../UiIcon.vue";

const props = defineProps<{
  projectId: string;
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
  { key: "source", label: "原文" },
  { key: "translation", label: "译文" },
  { key: "speaker", label: "角色" },
] as const;

function updateText(field: "source_text" | "target_text" | "speaker", event: Event) {
  const value = (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value;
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

function toggleReview(key: "source" | "translation" | "speaker") {
  const isConfirmed = props.cue.review[key] === "confirmed";
  emit("update", {
    review: { ...props.cue.review, [key]: isConfirmed ? "pending" : "confirmed" },
  });
}

const retranscribing = ref(false);
const candidateText = ref("");
const retranscribeError = ref("");

async function runRetranscribe() {
  if (retranscribing.value) return;
  retranscribing.value = true;
  retranscribeError.value = "";
  candidateText.value = "";
  try {
    const res = await api.retranscribeCue(
      props.projectId,
      props.cue.speech_start_ms,
      props.cue.speech_end_ms,
    );
    candidateText.value = res.candidate;
  } catch (failure) {
    retranscribeError.value = failure instanceof Error ? failure.message : String(failure);
  } finally {
    retranscribing.value = false;
  }
}

function applyCandidate() {
  if (!candidateText.value) return;
  const nextReview = { ...props.cue.review, source: "pending" as const };
  if (props.cue.target_text) nextReview.translation = "stale";
  emit("update", { source_text: candidateText.value, review: nextReview });
  candidateText.value = "";
}

function confirmAll() {
  emit("update", {
    review: { source: "confirmed", translation: "confirmed", speaker: "confirmed" },
  });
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
    <div class="source-field">
      <div class="source-head">
        <span class="label-inline field-label">
          原文
          <InfoTip text="日文副字幕；修改原文后未同步修改的译文将自动标为「可能过期」" />
        </span>
        <button
          class="confirm-all-link"
          type="button"
          :disabled="retranscribing"
          @click="runRetranscribe"
        >
          {{ retranscribing ? "重识别中…" : "局部重识别" }}
        </button>
      </div>
      <textarea rows="2" :value="cue.source_text" @input="updateText('source_text', $event)" />
      <div v-if="candidateText" class="candidate-bar">
        <span class="candidate-text">候选：{{ candidateText }}</span>
        <div class="actions">
          <button class="confirm-all-link" type="button" @click="applyCandidate">采用</button>
          <button class="confirm-all-link muted" type="button" @click="candidateText = ''">忽略</button>
        </div>
      </div>
      <p v-if="retranscribeError" class="stale-dot">{{ retranscribeError }}</p>
    </div>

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

    <label>
      角色
      <select :value="cue.speaker" @change="updateText('speaker', $event)">
        <option value="">未指定</option>
        <option v-for="sp in speakers" :key="sp.id" :value="sp.id">
          {{ sp.zh_name || sp.id
          }}{{ sp.ja_name && sp.ja_name !== sp.zh_name ? ` / ${sp.ja_name}` : "" }}
        </option>
        <option
          v-if="cue.speaker && !speakers.some((sp) => sp.id === cue.speaker)"
          :value="cue.speaker"
        >
          {{ cue.speaker }}
        </option>
      </select>
    </label>

    <div class="review-section">
      <div class="review-head">
        <span class="review-title">审核确认</span>
        <button
          class="confirm-all-link"
          type="button"
          :disabled="
            cue.review.source === 'confirmed' &&
            cue.review.translation === 'confirmed' &&
            cue.review.speaker === 'confirmed'
          "
          @click="confirmAll"
        >
          全部确认
        </button>
      </div>
      <div class="review-row">
        <div v-for="field in reviewsByField" :key="field.key" class="review-item">
          <button
            type="button"
            role="switch"
            class="switch-btn"
            :aria-checked="cue.review[field.key] === 'confirmed'"
            :aria-label="`${field.label}审核已确认`"
            @click="toggleReview(field.key)"
          >
            <span class="switch-thumb" />
          </button>
          <span
            class="review-label"
            :class="{ 'is-confirmed': cue.review[field.key] === 'confirmed' }"
            @click="toggleReview(field.key)"
          >
            {{ field.label }}
          </span>
          <span
            v-if="cue.review[field.key] === 'stale'"
            class="stale-dot"
            title="原文已修改，译文可能过期"
          >
            过期
          </span>
        </div>
      </div>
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
.source-field {
  display: grid;
  gap: 4px;
}
.source-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.field-label {
  font-size: 12px;
  font-weight: 500;
}
.candidate-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 6px;
  background: var(--accent-subtle);
  font-size: 12px;
}
.candidate-text {
  color: var(--text);
  overflow-wrap: anywhere;
}
.timing-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}
.review-section {
  display: grid;
  gap: 6px;
  padding-top: 2px;
}
.review-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.review-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}
.confirm-all-link {
  border: 0;
  background: transparent;
  padding: 2px 4px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  cursor: pointer;
}
.confirm-all-link:hover:not(:disabled) {
  background: var(--accent-subtle);
}
.confirm-all-link:disabled {
  color: var(--muted);
  opacity: 0.45;
  cursor: default;
}
.review-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 18px;
  min-height: 32px;
}
.review-item {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}
.review-label {
  font-size: 13px;
  color: var(--muted);
  cursor: pointer;
  user-select: none;
}
.review-label.is-confirmed {
  color: var(--text);
  font-weight: 500;
}
.stale-dot {
  font-size: 11px;
  color: var(--stale-ink);
  font-weight: 500;
}
.switch-btn {
  position: relative;
  width: 30px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: 999px;
  background: #d5d5d8;
  cursor: pointer;
  flex-shrink: 0;
  transition: background 0.15s ease;
}
.switch-btn[aria-checked="true"] {
  background: var(--accent);
}
.switch-thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.16);
  transition: transform 0.15s ease;
}
.switch-btn[aria-checked="true"] .switch-thumb {
  transform: translateX(12px);
}
@media (max-width: 640px) {
  .timing-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
