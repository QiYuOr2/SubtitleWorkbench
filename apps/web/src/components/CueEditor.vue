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
  { key: "speech_start_ms", label: "语音起", title: "语音起点 (ms)" },
  { key: "speech_end_ms", label: "语音终", title: "语音终点 (ms)" },
  { key: "display_start_ms", label: "字幕起", title: "字幕起点 (ms)" },
  { key: "display_end_ms", label: "字幕终", title: "字幕终点 (ms)" },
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
  <section class="pt-1 grid gap-3 shrink-0" aria-labelledby="edit-heading">
    <div class="section-head">
      <h2 id="edit-heading" class="text-14px font-semibold">编辑字幕</h2>
      <div class="actions-row">
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="!hasPrev"
          :title="`上一句 (${formatShortcutLabel(prevShortcut)})`"
          @click="emit('prev')"
        >
          上一句
        </button>
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="!hasNext"
          :title="`下一句 (${formatShortcutLabel(nextShortcut)})`"
          @click="emit('next')"
        >
          下一句 <span class="text-muted tabular-nums text-11px">{{ formatShortcutLabel(nextShortcut) }}</span>
        </button>
        <button
          class="btn btn-outline btn-sm"
          :class="{ 'btn-active': cue.locked }"
          type="button"
          @click="emit('update', { locked: !cue.locked })"
        >
          {{ cue.locked ? "取消锁定时间" : "锁定时间" }}
        </button>
        <button
          class="btn btn-ghost btn-sm btn-icon-sm"
          type="button"
          aria-label="移除所选字幕"
          title="移除所选字幕"
          @click="emit('remove')"
        >
          <UiIcon name="Trash" />
        </button>
      </div>
    </div>

    <label class="field-label">
      <span class="label-inline">译文 <InfoTip text="中文主字幕" /></span>
      <textarea
        class="field-control resize-y"
        rows="2"
        :value="cue.target_text"
        @input="updateText('target_text', $event)"
      />
    </label>

    <div class="grid gap-1.5">
      <div class="section-head">
        <span class="label-inline text-12px font-semibold text-ink">
          原文
          <InfoTip text="日文副字幕；修改原文后未同步修改的译文将自动标为「可能过期」" />
        </span>
        <button
          class="border-0 bg-transparent px-1.5 py-0.5 rounded text-12px font-medium text-accent cursor-pointer hover:not-disabled:bg-accent-subtle disabled:text-muted disabled:opacity-45 disabled:cursor-default"
          type="button"
          :disabled="retranscribing"
          @click="runRetranscribe"
        >
          {{ retranscribing ? "重识别中…" : "局部重识别" }}
        </button>
      </div>
      <textarea
        class="field-control resize-y"
        rows="2"
        :value="cue.source_text"
        @input="updateText('source_text', $event)"
      />
      <div v-if="candidateText" class="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-6px bg-accent-subtle text-12px">
        <span class="text-ink break-words">候选：{{ candidateText }}</span>
        <div class="actions-row shrink-0">
          <button
            class="border-0 bg-transparent px-1 py-0.5 rounded text-12px font-medium text-accent cursor-pointer hover:bg-white/60"
            type="button"
            @click="applyCandidate"
          >
            采用
          </button>
          <button
            class="border-0 bg-transparent px-1 py-0.5 rounded text-12px font-medium text-muted cursor-pointer hover:bg-white/60"
            type="button"
            @click="candidateText = ''"
          >
            忽略
          </button>
        </div>
      </div>
      <p v-if="retranscribeError" class="text-11px text-stale-ink font-medium">{{ retranscribeError }}</p>
    </div>

    <!-- Figma-style compact coordinate timing cells -->
    <div class="grid gap-1.5">
      <span class="text-12px font-semibold text-ink">时间区间</span>
      <div class="grid grid-cols-2 gap-1.5">
        <div v-for="field in timing" :key="field.key" class="fig-num" :title="field.title">
          <span class="text-11px text-muted select-none shrink-0">{{ field.label }}</span>
          <input
            class="fig-num-input"
            type="number"
            min="0"
            step="1"
            :aria-label="field.title"
            :value="cue[field.key]"
            @change="updateTiming(field.key, $event)"
          />
          <span class="text-11px text-muted select-none shrink-0">ms</span>
        </div>
      </div>
    </div>

    <!-- Speaker inline property row -->
    <div class="flex items-center justify-between gap-3">
      <span class="text-12px font-semibold text-ink shrink-0">角色</span>
      <select
        class="fig-control flex-1 max-w-65"
        aria-label="角色"
        :value="cue.speaker"
        @change="updateText('speaker', $event)"
      >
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
    </div>

    <!-- Review switches -->
    <div class="grid gap-1.5 pt-1 border-t border-line">
      <div class="section-head pt-1">
        <span class="text-12px font-semibold text-ink">审核确认</span>
        <button
          class="border-0 bg-transparent px-1.5 py-0.5 rounded text-12px font-medium text-accent cursor-pointer hover:not-disabled:bg-accent-subtle disabled:text-muted disabled:opacity-45 disabled:cursor-default"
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
      <div class="flex items-center flex-wrap gap-4.5 min-h-8">
        <div v-for="field in reviewsByField" :key="field.key" class="inline-flex items-center gap-1.75">
          <button
            type="button"
            role="switch"
            class="switch-track"
            :aria-checked="cue.review[field.key] === 'confirmed'"
            :aria-label="`${field.label}审核已确认`"
            @click="toggleReview(field.key)"
          >
            <span class="switch-thumb" :class="{ 'translate-x-3': cue.review[field.key] === 'confirmed' }" />
          </button>
          <span
            class="text-13px cursor-pointer select-none"
            :class="cue.review[field.key] === 'confirmed' ? 'text-ink font-medium' : 'text-muted'"
            @click="toggleReview(field.key)"
          >
            {{ field.label }}
          </span>
          <span
            v-if="cue.review[field.key] === 'stale'"
            class="text-11px text-stale-ink font-medium"
            title="原文已修改，译文可能过期"
          >
            过期
          </span>
        </div>
      </div>
    </div>
  </section>
</template>
