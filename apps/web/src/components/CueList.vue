<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { Cue, SpeakerProfile } from "../api";
import { formatSubtitleText, resolveSpeaker, reviews, timecode } from "../subtitles";
import UiIcon from "../UiIcon.vue";

const props = defineProps<{
  cues: Cue[];
  speakers: SpeakerProfile[];
  selectedID: string;
  stripTrailingPeriod: boolean;
}>();

const emit = defineEmits<{
  select: [id: string];
  add: [];
  importFile: [file: File];
}>();

const upload = ref<HTMLInputElement>();
const filter = ref<"all" | "pending" | "stale">("all");
const listContainer = ref<HTMLDivElement>();

watch(
  () => props.selectedID,
  async (id) => {
    if (!id) return;
    await nextTick();
    const el = listContainer.value?.querySelector<HTMLElement>(`[data-cue-id="${CSS.escape(id)}"]`);
    el?.scrollIntoView({ block: "nearest" });
  },
);

const pendingCount = computed(
  () =>
    props.cues.filter(
      (cue) => cue.review.source === "pending" || cue.review.translation === "pending",
    ).length,
);
const staleCount = computed(
  () => props.cues.filter((cue) => cue.review.translation === "stale").length,
);

const filteredCues = computed(() => {
  if (filter.value === "pending") {
    return props.cues.filter(
      (cue) => cue.review.source === "pending" || cue.review.translation === "pending",
    );
  }
  if (filter.value === "stale") {
    return props.cues.filter((cue) => cue.review.translation === "stale");
  }
  return props.cues;
});

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (file) emit("importFile", file);
}
</script>

<template>
  <section class="cue-list-section" aria-labelledby="subtitles-heading">
    <div class="list-toolbar">
      <div class="filter-pills" role="group" aria-label="字幕筛选">
        <button
          class="pill-btn"
          type="button"
          :aria-pressed="filter === 'all'"
          @click="filter = 'all'"
        >
          全部 ({{ cues.length }})
        </button>
        <button
          class="pill-btn"
          type="button"
          :aria-pressed="filter === 'pending'"
          @click="filter = 'pending'"
        >
          待复核 ({{ pendingCount }})
        </button>
        <button
          class="pill-btn"
          type="button"
          :aria-pressed="filter === 'stale'"
          @click="filter = 'stale'"
        >
          可能过期 ({{ staleCount }})
        </button>
      </div>
      <div class="actions">
        <input
          ref="upload"
          type="file"
          hidden
          accept=".json,.ass,application/json,text/plain"
          @change="handleFileChange"
        />
        <button class="btn ghost sm" type="button" @click="upload?.click()">
          <UiIcon name="Upload" /> 导入 JSON / ASS
        </button>
        <button class="btn outline sm" type="button" @click="emit('add')">
          <UiIcon name="Plus" /> 添加
        </button>
      </div>
    </div>

    <h2 id="subtitles-heading" class="sr-only">双语字幕列表</h2>

    <div v-if="filteredCues.length" ref="listContainer" class="cue-list-scroll">
      <button
        v-for="cue in filteredCues"
        :key="cue.id"
        type="button"
        class="cue-row"
        :class="{ 'is-selected': cue.id === selectedID }"
        :data-cue-id="cue.id"
        :aria-pressed="cue.id === selectedID"
        @click="emit('select', cue.id)"
      >
        <div class="cue-row-top">
          <div class="cue-row-meta">
            <span class="cue-time mono">{{ timecode(cue.display_start_ms) }}</span>
            <span v-if="cue.speaker" class="cue-speaker"><span v-if="resolveSpeaker(speakers, cue.speaker).color" class="spk-dot" :style="{ background: resolveSpeaker(speakers, cue.speaker).color }" />{{ resolveSpeaker(speakers, cue.speaker).zhName }}</span>
            <span v-if="cue.locked" class="muted">已锁定</span>
            <span v-if="cue.style_override && Object.keys(cue.style_override).length" class="custom-style-tag">自定义样式</span>
          </div>
          <span class="rev-pill" :class="`rev-${cue.review.translation}`">
            {{ reviews[cue.review.translation] }}
          </span>
        </div>
        <span class="cue-zh">
          {{
            formatSubtitleText(cue.target_text, stripTrailingPeriod) ||
            formatSubtitleText(cue.source_text, stripTrailingPeriod) ||
            "空白字幕"
          }}
        </span>
        <span v-if="cue.target_text && cue.source_text" class="cue-ja muted">
          {{ formatSubtitleText(cue.source_text, stripTrailingPeriod) }}
        </span>
      </button>
    </div>
    <div v-else class="cue-empty muted">
      {{ cues.length ? "当前筛选条件下没有字幕。" : "添加字幕，或导入已有的 JSON / ASS。" }}
    </div>
  </section>
</template>

<style scoped>
.cue-list-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.list-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.filter-pills {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}
.pill-btn {
  border: 1px solid var(--border);
  background: var(--subtle);
  color: var(--muted);
  border-radius: 999px;
  padding: 3px 9px;
  font-size: 12px;
  cursor: pointer;
}
.pill-btn[aria-pressed="true"] {
  background: var(--accent-subtle);
  color: var(--accent);
  border-color: #cfd1ee;
  font-weight: 500;
}
.cue-list-scroll {
  max-height: 224px;
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: 0;
  display: flex;
  flex-direction: column;
}
.cue-row {
  width: 100%;
  border: 0;
  border-bottom: 1px solid var(--border);
  background: #fff;
  padding: 8px 12px;
  text-align: left;
  display: grid;
  gap: 2px;
  cursor: pointer;
  position: relative;
}
.cue-row:last-child {
  border-bottom: 0;
}
.cue-row:hover {
  background: var(--subtle);
}
.cue-row.is-selected {
  background: var(--accent-subtle);
}
.cue-row.is-selected::before {
  content: "";
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--accent);
}
.cue-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11px;
}
.cue-row-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.cue-time {
  color: var(--accent);
  font-weight: 500;
}
.cue-speaker {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 600;
  color: var(--text);
}
.spk-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}
.cue-zh,
.cue-ja {
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cue-zh {
  font-size: 13px;
  font-weight: 500;
}
.cue-ja {
  font-size: 12px;
}
.custom-style-tag {
  font-size: 10px;
  color: var(--accent);
  font-weight: 500;
}
.rev-pill {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 999px;
  font-weight: 500;
  white-space: nowrap;
}
.rev-confirmed {
  background: var(--ok-bg);
  color: var(--ok-ink);
}
.rev-pending {
  background: var(--warn-bg);
  color: var(--warn-ink);
}
.rev-stale {
  background: var(--stale-bg);
  color: var(--stale-ink);
}
.cue-empty {
  background: var(--subtle);
  border-radius: var(--radius);
  padding: 20px 16px;
  text-align: center;
}
</style>
