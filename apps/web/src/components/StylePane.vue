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
  <section class="inspector" aria-labelledby="style-heading">
    <h2 id="style-heading" class="sr-only">字幕样式</h2>

    <!-- Scope Section (single clean inline selector, no nested tabs) -->
    <div class="prop-section scope-section">
      <div class="scope-row">
        <span class="label-inline prop-title">
          作用范围
          <InfoTip text="优先级：当前字幕 > 按角色 > 全部字幕；仅修改过的属性会覆盖上层" />
        </span>
        <div class="scope-controls">
          <select v-model="scope" class="fig-select scope-select" aria-label="样式作用范围">
            <option value="global">全部字幕</option>
            <option value="speaker">按角色</option>
            <option value="cue">当前字幕</option>
          </select>
          <select
            v-if="scope === 'speaker' && speakers.length"
            v-model="targetSpeakerId"
            class="fig-select scope-select"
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
            class="text-action"
            @click="resetScopeOverrides"
          >
            恢复继承
          </button>
        </div>
      </div>

      <p v-if="scope === 'speaker' && !speakers.length" class="scope-note muted">
        暂无角色，请先在「角色」标签页添加。
      </p>
      <p v-else-if="scope === 'cue' && selectedCue" class="scope-note">
        <span class="mono" style="color: var(--accent)">{{ timecode(selectedCue.display_start_ms) }}</span>
        · {{ selectedCue.target_text || selectedCue.source_text || "空白字幕" }}
      </p>
      <p v-else-if="scope === 'cue'" class="scope-note muted">
        请先在字幕列表或时间轴中选中一条字幕。
      </p>
    </div>

    <fieldset class="inspector-body" :disabled="!canEditCurrentScope">
      <!-- Typography: Chinese -->
      <div class="prop-section">
        <div class="prop-header">
          <span class="prop-title">中文主字幕</span>
          <span v-if="isOverridden('target_font') || isOverridden('target_size') || isOverridden('target_weight') || isOverridden('target_color')" class="ov-pill">已覆盖</span>
        </div>
        <div class="figma-grid-type">
          <select
            class="fig-select"
            aria-label="中文字体"
            :value="effectiveStyle.target_font"
            @change="applyPatch({ target_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in ZH_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
          <select
            class="fig-select"
            aria-label="中文文本粗细"
            :value="effectiveStyle.target_weight"
            @change="applyPatch({ target_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
          <div class="num-field" title="中文字号 (px)">
            <span class="num-prefix">字号</span>
            <input
              type="number"
              class="num-input mono"
              min="16"
              max="200"
              :value="effectiveStyle.target_size"
              @change="updateClampedNumber('target_size', 16, 200, $event, true)"
            />
          </div>
        </div>
        <div class="color-strip">
          <div class="hex-box">
            <input
              class="color-chip"
              type="color"
              :value="effectiveStyle.target_color"
              aria-label="中文字体颜色"
              @input="applyPatch({ target_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="mono hex-code">{{ effectiveStyle.target_color.toUpperCase() }}</span>
          </div>
          <div class="swatch-list">
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="swatch-dot"
              :class="{ 'is-active': effectiveStyle.target_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`中文颜色 ${hex}`"
              @click="applyPatch({ target_color: hex })"
            />
          </div>
        </div>
      </div>

      <!-- Typography: Japanese -->
      <div class="prop-section">
        <div class="prop-header">
          <span class="prop-title">日文副字幕</span>
          <span v-if="isOverridden('source_font') || isOverridden('source_size') || isOverridden('source_weight') || isOverridden('source_color')" class="ov-pill">已覆盖</span>
        </div>
        <div class="figma-grid-type">
          <select
            class="fig-select"
            aria-label="日文字体"
            :value="effectiveStyle.source_font"
            @change="applyPatch({ source_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in JA_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
          <select
            class="fig-select"
            aria-label="日文文本粗细"
            :value="effectiveStyle.source_weight"
            @change="applyPatch({ source_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
          <div class="num-field" title="日文字号 (px)">
            <span class="num-prefix">字号</span>
            <input
              type="number"
              class="num-input mono"
              min="12"
              max="200"
              :value="effectiveStyle.source_size"
              @change="updateClampedNumber('source_size', 12, 200, $event, true)"
            />
          </div>
        </div>
        <div class="color-strip">
          <div class="hex-box">
            <input
              class="color-chip"
              type="color"
              :value="effectiveStyle.source_color"
              aria-label="日文字体颜色"
              @input="applyPatch({ source_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="mono hex-code">{{ effectiveStyle.source_color.toUpperCase() }}</span>
          </div>
          <div class="swatch-list">
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="swatch-dot"
              :class="{ 'is-active': effectiveStyle.source_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`日文颜色 ${hex}`"
              @click="applyPatch({ source_color: hex })"
            />
          </div>
        </div>
      </div>

      <!-- Background Box (Figma Fill-style toggleable section) -->
      <div class="prop-section">
        <div class="prop-header">
          <span class="label-inline prop-title">
            底框填充
            <InfoTip text="开启后将在画面预览、FFmpeg 验收帧与压制视频中渲染半透明深色底框；支持满宽安全区或紧贴文字宽度" />
          </span>
          <button
            type="button"
            role="switch"
            class="switch-btn"
            :aria-checked="effectiveStyle.show_box"
            aria-label="显示字幕底框"
            @click="applyPatch({ show_box: !effectiveStyle.show_box })"
          >
            <span class="switch-thumb" />
          </button>
        </div>

        <div v-if="effectiveStyle.show_box" class="box-controls">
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

          <div class="opacity-control">
            <input
              class="mini-slider"
              type="range"
              min="0"
              max="100"
              aria-label="底框不透明度"
              :value="effectiveStyle.box_opacity"
              @input="updateClampedNumber('box_opacity', 0, 100, $event, false)"
            />
            <div class="num-field compact-num" title="底框不透明度 (%)">
              <input
                type="number"
                class="num-input mono"
                min="0"
                max="100"
                :value="effectiveStyle.box_opacity"
                @change="updateClampedNumber('box_opacity', 0, 100, $event, true)"
              />
              <span class="num-suffix">%</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Layout, Stroke & Punctuation (Figma compact property grid) -->
      <div class="prop-section">
        <div class="prop-header">
          <span class="prop-title">布局与描边</span>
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

        <div class="figma-grid-3">
          <div class="num-field" title="底部锚点：从画面顶部计（也可直接在视频画面拖动字幕块）">
            <span class="num-prefix">Y</span>
            <input
              type="number"
              class="num-input mono"
              min="50"
              max="99"
              :value="effectiveStyle.bottom_anchor"
              @change="updateClampedNumber('bottom_anchor', 50, 99, $event, true)"
            />
            <span class="num-suffix">%</span>
          </div>
          <div class="num-field" title="左右安全边距 (%)">
            <span class="num-prefix">边距</span>
            <input
              type="number"
              class="num-input mono"
              min="2"
              max="15"
              :value="effectiveStyle.safe_margin_pct"
              @change="updateClampedNumber('safe_margin_pct', 2, 15, $event, true)"
            />
            <span class="num-suffix">%</span>
          </div>
          <div class="num-field" title="文字描边宽度 (px)">
            <span class="num-prefix">描边</span>
            <input
              type="number"
              class="num-input mono"
              min="0"
              max="5"
              :value="effectiveStyle.outline_width"
              @change="updateClampedNumber('outline_width', 0, 5, $event, true)"
            />
            <span class="num-suffix">px</span>
          </div>
        </div>

        <div class="inline-option">
          <span class="label-inline">
            仅去掉句末句号「。」
            <InfoTip text="只清理文本末尾的句号，保留句中句号、问号与省略号" />
          </span>
          <button
            type="button"
            role="switch"
            class="switch-btn"
            :aria-checked="effectiveStyle.strip_trailing_period"
            aria-label="仅去掉句末句号"
            @click="applyPatch({ strip_trailing_period: !effectiveStyle.strip_trailing_period })"
          >
            <span class="switch-thumb" />
          </button>
        </div>
      </div>
    </fieldset>
  </section>
</template>

<style scoped>
.inspector {
  display: grid;
}
.inspector-body {
  border: 0;
  padding: 0;
  margin: 0;
  display: grid;
}
.inspector-body:disabled {
  opacity: 0.48;
}
.prop-section {
  padding: 12px 0;
  border-bottom: 1px solid var(--border);
  display: grid;
  gap: 8px;
}
.prop-section:first-child {
  padding-top: 0;
}
.prop-section:last-child {
  border-bottom: 0;
}
.prop-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.prop-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}
.scope-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.scope-controls {
  display: flex;
  align-items: center;
  gap: 6px;
}
.fig-select {
  height: 30px;
  min-height: 30px;
  padding: 0 8px;
  font-size: 12px;
  border: 1px solid transparent;
  border-radius: 6px;
  background-color: var(--subtle);
  transition: border-color 0.12s ease, background-color 0.12s ease;
}
.fig-select:hover {
  border-color: var(--field-border);
}
.fig-select:focus {
  background-color: #fff;
  border-color: var(--accent);
  outline: none;
}
.scope-select {
  width: auto;
}
.scope-note {
  font-size: 12px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.text-action {
  border: 0;
  background: transparent;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  cursor: pointer;
}
.text-action:hover {
  background: var(--accent-subtle);
}
.ov-pill {
  font-size: 10px;
  font-weight: 500;
  color: var(--accent);
  background: var(--accent-subtle);
  padding: 1px 6px;
  border-radius: 999px;
}
.figma-grid-type {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(0, 0.95fr) 86px;
  gap: 6px;
}
.figma-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}
.num-field {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 30px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: var(--subtle);
  transition: border-color 0.12s ease, background-color 0.12s ease;
}
.num-field:hover {
  border-color: var(--field-border);
}
.num-field:focus-within {
  background: #fff;
  border-color: var(--accent);
}
.num-prefix,
.num-suffix {
  font-size: 11px;
  color: var(--muted);
  user-select: none;
  flex-shrink: 0;
}
/* Higher specificity than global input:not(...):not(...):not(...) rule */
.num-field input.num-input[type="number"] {
  border: 0;
  border-radius: 0;
  padding: 0;
  margin: 0;
  min-height: 0;
  height: 100%;
  width: 100%;
  background: transparent;
  box-shadow: none;
  outline: none;
  font-size: 12px;
  color: var(--text);
  text-align: right;
  appearance: textfield;
  -moz-appearance: textfield;
}
.num-field input.num-input[type="number"]::-webkit-inner-spin-button,
.num-field input.num-input[type="number"]::-webkit-outer-spin-button {
  -webkit-appearance: none;
  margin: 0;
}
.color-strip {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.hex-box {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 8px 0 6px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: var(--subtle);
  transition: border-color 0.12s ease, background-color 0.12s ease;
}
.hex-box:hover {
  border-color: var(--field-border);
}
.color-chip {
  width: 16px;
  height: 16px;
  min-height: 16px;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}
.color-chip::-webkit-color-swatch-wrapper {
  padding: 0;
}
.color-chip::-webkit-color-swatch {
  border: 1px solid rgb(0 0 0 / 0.16);
  border-radius: 4px;
}
.hex-code {
  font-size: 12px;
  color: var(--text);
}
.swatch-list {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.swatch-dot {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 1px solid rgb(0 0 0 / 0.18);
  padding: 0;
  cursor: pointer;
}
.swatch-dot.is-active {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.box-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.opacity-control {
  flex: 1;
  min-width: 140px;
  display: flex;
  align-items: center;
  gap: 8px;
}
.mini-slider {
  flex: 1;
  margin: 0;
}
.compact-num {
  width: 58px;
  flex-shrink: 0;
}
.inline-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: var(--muted);
  padding-top: 2px;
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
</style>
