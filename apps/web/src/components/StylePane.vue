<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { Cue, SpeakerProfile, StyleOverride, SubtitleStyle } from "../api";
import {
  COLOR_SWATCHES,
  FONT_WEIGHT_OPTIONS,
  JA_FONT_OPTIONS,
  resolveEffectiveStyle,
  timecode,
  ZH_FONT_OPTIONS,
} from "../subtitles";
import InfoTip from "./InfoTip.vue";

const props = defineProps<{
  globalStyle: SubtitleStyle;
  speakers: SpeakerProfile[];
  selectedCue?: Cue;
}>();

const emit = defineEmits<{
  updateGlobal: [patch: Partial<SubtitleStyle>, trackHistory?: boolean];
  updateSpeakerStyle: [speakerId: string, override: StyleOverride | undefined, trackHistory?: boolean];
  updateCueStyle: [cueId: string, override: StyleOverride | undefined, trackHistory?: boolean];
}>();

type Scope = "global" | "speaker" | "cue";
const scope = ref<Scope>("global");
const targetSpeakerId = ref("");

watch(
  () => [props.speakers, props.selectedCue?.speaker] as const,
  ([speakers, cueSpeaker]) => {
    if (cueSpeaker && speakers.some((sp) => sp.id === cueSpeaker)) {
      if (!targetSpeakerId.value) targetSpeakerId.value = cueSpeaker;
    } else if (!speakers.some((sp) => sp.id === targetSpeakerId.value)) {
      targetSpeakerId.value = speakers[0]?.id ?? "";
    }
  },
  { immediate: true },
);

const activeSpeaker = computed(() =>
  props.speakers.find((sp) => sp.id === targetSpeakerId.value),
);

const selectedCueSpeaker = computed(() =>
  props.selectedCue
    ? props.speakers.find((sp) => sp.id === props.selectedCue?.speaker)
    : undefined,
);

const currentOverride = computed<StyleOverride>(() => {
  if (scope.value === "speaker") return activeSpeaker.value?.style_override ?? {};
  if (scope.value === "cue") return props.selectedCue?.style_override ?? {};
  return {};
});

const overrideCount = computed(() => Object.keys(currentOverride.value).length);

const effectiveStyle = computed<SubtitleStyle>(() => {
  if (scope.value === "speaker") {
    return resolveEffectiveStyle(props.globalStyle, activeSpeaker.value?.style_override);
  }
  if (scope.value === "cue") {
    return resolveEffectiveStyle(
      props.globalStyle,
      selectedCueSpeaker.value?.style_override,
      props.selectedCue?.style_override,
    );
  }
  return props.globalStyle;
});

const canEditCurrentScope = computed(() => {
  if (scope.value === "global") return true;
  if (scope.value === "speaker") return !!activeSpeaker.value;
  return !!props.selectedCue;
});

function isOverridden(key: keyof SubtitleStyle): boolean {
  return scope.value !== "global" && currentOverride.value[key] !== undefined;
}

function applyPatch(patch: Partial<SubtitleStyle>, trackHistory = true) {
  if (scope.value === "global") {
    emit("updateGlobal", patch, trackHistory);
    return;
  }
  if (scope.value === "speaker" && activeSpeaker.value) {
    emit(
      "updateSpeakerStyle",
      activeSpeaker.value.id,
      { ...currentOverride.value, ...patch },
      trackHistory,
    );
    return;
  }
  if (scope.value === "cue" && props.selectedCue) {
    emit(
      "updateCueStyle",
      props.selectedCue.id,
      { ...currentOverride.value, ...patch },
      trackHistory,
    );
  }
}

function resetScopeOverrides() {
  if (scope.value === "speaker" && activeSpeaker.value) {
    emit("updateSpeakerStyle", activeSpeaker.value.id, undefined, true);
  } else if (scope.value === "cue" && props.selectedCue) {
    emit("updateCueStyle", props.selectedCue.id, undefined, true);
  }
}

function updateClampedNumber(
  key: "target_size" | "source_size" | "bottom_anchor" | "box_opacity" | "outline_width" | "safe_margin_pct",
  minVal: number,
  maxVal: number,
  event: Event,
  trackHistory = true,
) {
  const input = event.target as HTMLInputElement;
  const value = input.valueAsNumber;
  if (!Number.isFinite(value)) {
    input.value = String(effectiveStyle.value[key]);
    return;
  }
  const clamped = Math.max(minVal, Math.min(maxVal, Math.round(value)));
  input.value = String(clamped);
  applyPatch({ [key]: clamped }, trackHistory);
}
</script>

<template>
  <section class="grid" aria-labelledby="style-heading">
    <h2 id="style-heading" class="sr-only">字幕样式</h2>

    <!-- Scope -->
    <div class="pb-3 border-b border-line grid gap-2">
      <div class="flex items-center justify-between gap-2 flex-wrap">
        <span class="label-inline text-12px font-semibold text-ink">
          作用范围
          <InfoTip text="优先级：当前字幕 > 按角色 > 全部字幕；仅修改过的属性会覆盖上层" />
        </span>
        <div class="flex items-center gap-1.5">
          <select v-model="scope" class="fig-control w-auto" aria-label="样式作用范围">
            <option value="global">全部字幕</option>
            <option value="speaker">按角色</option>
            <option value="cue">当前字幕</option>
          </select>
          <select
            v-if="scope === 'speaker' && speakers.length"
            v-model="targetSpeakerId"
            class="fig-control w-auto"
            aria-label="选择角色"
          >
            <option v-for="sp in speakers" :key="sp.id" :value="sp.id">
              {{ sp.zh_name || sp.id }}
              {{ sp.style_override && Object.keys(sp.style_override).length ? `(${Object.keys(sp.style_override).length})` : "" }}
            </option>
          </select>
          <button
            v-if="scope !== 'global' && overrideCount > 0"
            type="button"
            class="border-0 bg-transparent px-1.5 py-0.5 rounded text-12px font-medium text-accent cursor-pointer hover:bg-accent-subtle"
            @click="resetScopeOverrides"
          >
            恢复继承
          </button>
        </div>
      </div>

      <p v-if="scope === 'speaker' && !speakers.length" class="text-12px text-muted">
        暂无角色，请先在「角色」标签页添加。
      </p>
      <p v-else-if="scope === 'cue' && selectedCue" class="text-12px leading-relaxed break-words">
        <span class="tabular-nums text-accent">{{ timecode(selectedCue.display_start_ms) }}</span>
        · {{ selectedCue.target_text || selectedCue.source_text || "空白字幕" }}
      </p>
      <p v-else-if="scope === 'cue'" class="text-12px text-muted">
        请先在字幕列表或时间轴中选中一条字幕。
      </p>
    </div>

    <fieldset class="border-0 p-0 m-0 grid disabled:opacity-48" :disabled="!canEditCurrentScope">
      <!-- Typography: Chinese -->
      <div class="py-3 border-b border-line grid gap-2">
        <div class="section-head">
          <span class="text-12px font-semibold text-ink">中文主字幕</span>
          <span
            v-if="isOverridden('target_font') || isOverridden('target_size') || isOverridden('target_weight') || isOverridden('target_color')"
            class="px-1.5 py-0.5 rounded-full text-10px font-medium text-accent bg-accent-subtle"
          >
            已覆盖
          </span>
        </div>
        <div class="grid grid-cols-[minmax(0,1.35fr)_minmax(0,0.95fr)_86px] gap-1.5">
          <select
            class="fig-control w-full min-w-0"
            aria-label="中文字体"
            :value="effectiveStyle.target_font"
            @change="applyPatch({ target_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in ZH_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
          <select
            class="fig-control w-full min-w-0"
            aria-label="中文文本粗细"
            :value="effectiveStyle.target_weight"
            @change="applyPatch({ target_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
          <div class="fig-num" title="中文字号 (px)">
            <span class="text-11px text-muted select-none shrink-0">字号</span>
            <input
              type="number"
              class="fig-num-input"
              min="16"
              max="200"
              :value="effectiveStyle.target_size"
              @change="updateClampedNumber('target_size', 16, 200, $event, true)"
            />
          </div>
        </div>
        <div class="flex items-center gap-2.5 flex-wrap">
          <div class="inline-flex items-center gap-1.5 h-7.5 pl-1.5 pr-2 rounded-6px border border-transparent bg-subtle transition-colors hover:border-field">
            <input
              class="color-swatch-input size-4 p-0 border-0 bg-transparent cursor-pointer"
              type="color"
              :value="effectiveStyle.target_color"
              aria-label="中文字体颜色"
              @input="applyPatch({ target_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="text-12px text-ink tabular-nums">{{ effectiveStyle.target_color.toUpperCase() }}</span>
          </div>
          <div class="inline-flex items-center gap-1.5">
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="size-4 rounded-full border border-black/18 p-0 cursor-pointer"
              :class="{ 'outline-2 outline-accent outline-offset-1': effectiveStyle.target_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`中文颜色 ${hex}`"
              @click="applyPatch({ target_color: hex })"
            />
          </div>
        </div>
      </div>

      <!-- Typography: Japanese -->
      <div class="py-3 border-b border-line grid gap-2">
        <div class="section-head">
          <span class="text-12px font-semibold text-ink">日文副字幕</span>
          <span
            v-if="isOverridden('source_font') || isOverridden('source_size') || isOverridden('source_weight') || isOverridden('source_color')"
            class="px-1.5 py-0.5 rounded-full text-10px font-medium text-accent bg-accent-subtle"
          >
            已覆盖
          </span>
        </div>
        <div class="grid grid-cols-[minmax(0,1.35fr)_minmax(0,0.95fr)_86px] gap-1.5">
          <select
            class="fig-control w-full min-w-0"
            aria-label="日文字体"
            :value="effectiveStyle.source_font"
            @change="applyPatch({ source_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in JA_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
          <select
            class="fig-control w-full min-w-0"
            aria-label="日文文本粗细"
            :value="effectiveStyle.source_weight"
            @change="applyPatch({ source_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
          <div class="fig-num" title="日文字号 (px)">
            <span class="text-11px text-muted select-none shrink-0">字号</span>
            <input
              type="number"
              class="fig-num-input"
              min="12"
              max="200"
              :value="effectiveStyle.source_size"
              @change="updateClampedNumber('source_size', 12, 200, $event, true)"
            />
          </div>
        </div>
        <div class="flex items-center gap-2.5 flex-wrap">
          <div class="inline-flex items-center gap-1.5 h-7.5 pl-1.5 pr-2 rounded-6px border border-transparent bg-subtle transition-colors hover:border-field">
            <input
              class="color-swatch-input size-4 p-0 border-0 bg-transparent cursor-pointer"
              type="color"
              :value="effectiveStyle.source_color"
              aria-label="日文字体颜色"
              @input="applyPatch({ source_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="text-12px text-ink tabular-nums">{{ effectiveStyle.source_color.toUpperCase() }}</span>
          </div>
          <div class="inline-flex items-center gap-1.5">
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="size-4 rounded-full border border-black/18 p-0 cursor-pointer"
              :class="{ 'outline-2 outline-accent outline-offset-1': effectiveStyle.source_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`日文颜色 ${hex}`"
              @click="applyPatch({ source_color: hex })"
            />
          </div>
        </div>
      </div>

      <!-- Background Box -->
      <div class="py-3 border-b border-line grid gap-2">
        <div class="section-head">
          <span class="label-inline text-12px font-semibold text-ink">
            底框填充
            <InfoTip text="开启后将在画面预览、FFmpeg 验收帧与压制视频中渲染半透明深色底框；支持满宽安全区或紧贴文字宽度" />
          </span>
          <button
            type="button"
            role="switch"
            class="switch-track"
            :aria-checked="effectiveStyle.show_box"
            aria-label="显示字幕底框"
            @click="applyPatch({ show_box: !effectiveStyle.show_box })"
          >
            <span class="switch-thumb" :class="{ 'translate-x-3': effectiveStyle.show_box }" />
          </button>
        </div>

        <div v-if="effectiveStyle.show_box" class="flex items-center justify-between gap-2.5 flex-wrap">
          <div class="seg-tabs" role="group" aria-label="底框宽度模式">
            <button
              type="button"
              class="seg-tab"
              :aria-pressed="effectiveStyle.box_mode === 'full'"
              @click="applyPatch({ box_mode: 'full' })"
            >
              满宽
            </button>
            <button
              type="button"
              class="seg-tab"
              :aria-pressed="effectiveStyle.box_mode === 'fit'"
              @click="applyPatch({ box_mode: 'fit' })"
            >
              紧贴文字
            </button>
          </div>

          <div class="flex-1 min-w-35 flex items-center gap-2">
            <input
              class="flex-1 m-0 accent-accent cursor-pointer"
              type="range"
              min="0"
              max="100"
              aria-label="底框不透明度"
              :value="effectiveStyle.box_opacity"
              @input="updateClampedNumber('box_opacity', 0, 100, $event, false)"
            />
            <div class="fig-num w-14.5 shrink-0" title="底框不透明度 (%)">
              <input
                type="number"
                class="fig-num-input"
                min="0"
                max="100"
                :value="effectiveStyle.box_opacity"
                @change="updateClampedNumber('box_opacity', 0, 100, $event, true)"
              />
              <span class="text-11px text-muted select-none shrink-0">%</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Layout, Stroke & Punctuation -->
      <div class="pt-3 grid gap-2">
        <div class="section-head">
          <span class="text-12px font-semibold text-ink">布局与描边</span>
          <div class="seg-tabs" role="group" aria-label="双语顺序">
            <button
              type="button"
              class="seg-tab"
              :aria-pressed="effectiveStyle.order === 'zh-top'"
              @click="applyPatch({ order: 'zh-top' })"
            >
              中上 / 日下
            </button>
            <button
              type="button"
              class="seg-tab"
              :aria-pressed="effectiveStyle.order === 'ja-top'"
              @click="applyPatch({ order: 'ja-top' })"
            >
              日上 / 中下
            </button>
          </div>
        </div>

        <div class="grid grid-cols-3 gap-1.5">
          <div class="fig-num" title="底部锚点：从画面顶部计（也可直接在视频画面拖动字幕块）">
            <span class="text-11px text-muted select-none shrink-0">Y</span>
            <input
              type="number"
              class="fig-num-input"
              min="50"
              max="99"
              :value="effectiveStyle.bottom_anchor"
              @change="updateClampedNumber('bottom_anchor', 50, 99, $event, true)"
            />
            <span class="text-11px text-muted select-none shrink-0">%</span>
          </div>
          <div class="fig-num" title="左右安全边距 (%)">
            <span class="text-11px text-muted select-none shrink-0">边距</span>
            <input
              type="number"
              class="fig-num-input"
              min="2"
              max="15"
              :value="effectiveStyle.safe_margin_pct"
              @change="updateClampedNumber('safe_margin_pct', 2, 15, $event, true)"
            />
            <span class="text-11px text-muted select-none shrink-0">%</span>
          </div>
          <div class="fig-num" title="文字描边宽度 (px)">
            <span class="text-11px text-muted select-none shrink-0">描边</span>
            <input
              type="number"
              class="fig-num-input"
              min="0"
              max="5"
              :value="effectiveStyle.outline_width"
              @change="updateClampedNumber('outline_width', 0, 5, $event, true)"
            />
            <span class="text-11px text-muted select-none shrink-0">px</span>
          </div>
        </div>

        <div class="flex items-center justify-between gap-2 text-12px text-muted pt-0.5">
          <span class="label-inline">
            仅去掉句末句号「。」
            <InfoTip text="只清理文本末尾的句号，保留句中句号、问号与省略号" />
          </span>
          <button
            type="button"
            role="switch"
            class="switch-track"
            :aria-checked="effectiveStyle.strip_trailing_period"
            aria-label="仅去掉句末句号"
            @click="applyPatch({ strip_trailing_period: !effectiveStyle.strip_trailing_period })"
          >
            <span class="switch-thumb" :class="{ 'translate-x-3': effectiveStyle.strip_trailing_period }" />
          </button>
        </div>
      </div>
    </fieldset>
  </section>
</template>
