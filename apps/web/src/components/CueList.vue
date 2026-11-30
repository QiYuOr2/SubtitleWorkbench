<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { Cue, SpeakerProfile } from "../api";
import { formatSubtitleText, resolveSpeaker, reviews, timecode } from "../subtitles";
import ContextMenu, { type ContextMenuItem } from "./ContextMenu.vue";
import InfoTip from "./InfoTip.vue";
import UiIcon from "../UiIcon.vue";

const props = defineProps<{
  cues: Cue[];
  speakers: SpeakerProfile[];
  selectedID: string;
  stripTrailingPeriod: boolean;
  hasActiveJob?: boolean;
  recentCueIds?: string[];
}>();

const emit = defineEmits<{
  select: [id: string];
  add: [];
  importFile: [file: File];
  toggleStripPeriod: [value: boolean];
  deleteCue: [id: string];
  retranscribeCue: [cue: Cue];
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

watch([pendingCount, staleCount], ([pending, stale]) => {
  if (filter.value === "pending" && pending === 0) filter.value = "all";
  if (filter.value === "stale" && stale === 0) filter.value = "all";
});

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

const recentSet = computed(() => new Set(props.recentCueIds ?? []));

const menu = ref<{ open: boolean; x: number; y: number; cue: Cue | null }>({
  open: false,
  x: 0,
  y: 0,
  cue: null,
});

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

function reviewBadgeClass(state: Cue["review"]["translation"]) {
  if (state === "confirmed") return "bg-ok-bg text-ok-ink";
  if (state === "stale") return "bg-stale-bg text-stale-ink";
  return "bg-warn-bg text-warn-ink";
}
</script>

<template>
  <section class="flex-1 min-h-56 flex flex-col gap-2" aria-labelledby="subtitles-heading">
    <div class="flex items-center justify-between gap-2 flex-wrap">
      <div class="flex items-center gap-1 flex-wrap" role="group" aria-label="字幕筛选">
        <button
          v-if="cues.length > 0"
          class="border border-line bg-subtle text-muted rounded-full px-2.25 py-0.75 text-12px cursor-pointer aria-[pressed=true]:bg-accent-subtle aria-[pressed=true]:text-accent aria-[pressed=true]:border-[#cfd1ee] aria-[pressed=true]:font-medium"
          type="button"
          :aria-pressed="filter === 'all'"
          @click="filter = 'all'"
        >
          全部 ({{ cues.length }})
        </button>
        <button
          v-if="pendingCount > 0"
          class="border border-line bg-subtle text-muted rounded-full px-2.25 py-0.75 text-12px cursor-pointer aria-[pressed=true]:bg-accent-subtle aria-[pressed=true]:text-accent aria-[pressed=true]:border-[#cfd1ee] aria-[pressed=true]:font-medium"
          type="button"
          :aria-pressed="filter === 'pending'"
          @click="filter = 'pending'"
        >
          待复核 ({{ pendingCount }})
        </button>
        <button
          v-if="staleCount > 0"
          class="border border-line bg-subtle text-muted rounded-full px-2.25 py-0.75 text-12px cursor-pointer aria-[pressed=true]:bg-accent-subtle aria-[pressed=true]:text-accent aria-[pressed=true]:border-[#cfd1ee] aria-[pressed=true]:font-medium"
          type="button"
          :aria-pressed="filter === 'stale'"
          @click="filter = 'stale'"
        >
          可能过期 ({{ staleCount }})
        </button>
      </div>
      <div class="actions-row">
        <input
          ref="upload"
          type="file"
          hidden
          accept=".json,.ass,application/json,text/plain"
          @change="handleFileChange"
        />
        <button class="btn btn-ghost btn-sm" type="button" @click="upload?.click()">
          <UiIcon name="Upload" /> 导入 JSON / ASS
        </button>
        <button class="btn btn-outline btn-sm" type="button" @click="emit('add')">
          <UiIcon name="Plus" /> 添加
        </button>
      </div>
    </div>

    <h2 id="subtitles-heading" class="sr-only">双语字幕列表</h2>

    <div
      v-if="filteredCues.length"
      ref="listContainer"
      class="flex-1 min-h-40 overflow-y-auto border border-line rounded-none flex flex-col divide-y divide-line"
    >
      <button
        v-for="cue in filteredCues"
        :key="cue.id"
        type="button"
        class="w-full border-0 px-3 py-2 text-left grid gap-0.5 cursor-pointer relative transition-colors"
        :class="
          cue.id === selectedID
            ? 'bg-accent-subtle before:content-empty before:absolute before:left-0 before:inset-y-0 before:w-0.75 before:bg-accent'
            : 'bg-white hover:bg-subtle'
        "
        :data-cue-id="cue.id"
        :aria-pressed="cue.id === selectedID"
        @click="emit('select', cue.id)"
        @contextmenu.prevent="openCueMenu(cue, $event)"
      >
        <div class="flex items-center justify-between gap-2 text-11px">
          <div class="flex items-center gap-2 min-w-0">
            <span class="text-accent font-medium tabular-nums">{{ timecode(cue.display_start_ms) }}</span>
            <span v-if="cue.speaker" class="inline-flex items-center gap-1.25 font-semibold text-ink">
              <span
                v-if="resolveSpeaker(speakers, cue.speaker).color"
                class="size-1.75 rounded-full shrink-0"
                :style="{ background: resolveSpeaker(speakers, cue.speaker).color }"
              />
              {{ resolveSpeaker(speakers, cue.speaker).zhName }}
            </span>
            <span v-if="recentSet.has(cue.id)" class="px-1.5 py-0.25 rounded-full bg-ok-bg text-ok-ink text-10px font-medium">新识别</span>
            <span v-if="cue.locked" class="text-muted">已锁定</span>
            <span
              v-if="cue.style_override && Object.keys(cue.style_override).length"
              class="text-10px text-accent font-medium"
            >
              自定义样式
            </span>
          </div>
          <span class="badge-pill" :class="reviewBadgeClass(cue.review.translation)">
            {{ reviews[cue.review.translation] }}
          </span>
        </div>
        <span class="block truncate text-13px font-medium text-ink">
          {{
            formatSubtitleText(cue.target_text, stripTrailingPeriod) ||
            formatSubtitleText(cue.source_text, stripTrailingPeriod) ||
            "空白字幕"
          }}
        </span>
        <span v-if="cue.target_text && cue.source_text" class="block truncate text-12px text-muted">
          {{ formatSubtitleText(cue.source_text, stripTrailingPeriod) }}
        </span>
      </button>
    </div>
    <div v-else class="bg-subtle rounded-lg px-4 py-5 text-center text-13px text-muted">
      {{ cues.length ? "当前筛选条件下没有字幕。" : "添加字幕，或导入已有的 JSON / ASS。" }}
    </div>

    <div class="flex items-center justify-between gap-2 pt-0.5 text-12px text-muted">
      <span class="label-inline">
        去句末句号
        <InfoTip text="仅移除每条字幕末尾的「。」，保留句中句号、问号与省略号" />
      </span>
      <button
        type="button"
        role="switch"
        class="switch-track"
        :aria-checked="stripTrailingPeriod"
        aria-label="去句末句号"
        @click="emit('toggleStripPeriod', !stripTrailingPeriod)"
      >
        <span class="switch-thumb" :class="{ 'translate-x-3': stripTrailingPeriod }" />
      </button>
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
