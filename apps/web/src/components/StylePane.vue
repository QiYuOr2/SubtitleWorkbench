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

function updateNumber(
  key: "target_size" | "source_size" | "bottom_anchor" | "box_opacity" | "outline_width" | "safe_margin_pct",
  event: Event,
  trackHistory = false,
) {
  const value = (event.target as HTMLInputElement).valueAsNumber;
  if (!Number.isFinite(value)) return;
  applyPatch({ [key]: Math.round(value) }, trackHistory);
}
</script>

<template>
  <section class="style-pane" aria-labelledby="style-heading">
    <h2 id="style-heading" class="sr-only">字幕样式</h2>

    <!-- 3-Tier Scope Switcher -->
    <div class="scope-bar">
      <div class="scope-head">
        <div class="seg-tabs" role="group" aria-label="样式作用范围">
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="scope === 'global'"
            @click="scope = 'global'"
          >
            全局（全部字幕）
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="scope === 'speaker'"
            @click="scope = 'speaker'"
          >
            按角色
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="scope === 'cue'"
            @click="scope = 'cue'"
          >
            当前字幕
          </button>
        </div>

        <button
          v-if="scope !== 'global' && overrideCount > 0"
          type="button"
          class="reset-link"
          @click="resetScopeOverrides"
        >
          恢复继承 ({{ overrideCount }})
        </button>
      </div>

      <p v-if="scope === 'global'" class="scope-desc muted">
        默认作用于全部字幕；被角色或单条单独修改过的属性将优先使用覆盖值。
      </p>

      <div v-else-if="scope === 'speaker'" class="scope-target">
        <template v-if="speakers.length">
          <select v-model="targetSpeakerId" aria-label="选择要自定义样式的角色">
            <option v-for="sp in speakers" :key="sp.id" :value="sp.id">
              角色：{{ sp.zh_name || sp.id }}
              {{ sp.style_override && Object.keys(sp.style_override).length ? `（已覆盖 ${Object.keys(sp.style_override).length} 项）` : "（继承全局）" }}
            </option>
          </select>
        </template>
        <p v-else class="scope-desc muted">
          暂无角色，请先在「角色」标签页新增角色后再按角色自定义样式。
        </p>
      </div>

      <div v-else class="scope-target">
        <p v-if="selectedCue" class="scope-desc">
          当前选中：<span class="mono" style="color: var(--accent)">{{ timecode(selectedCue.display_start_ms) }}</span>
          · {{ selectedCue.target_text || selectedCue.source_text || "空白字幕" }}
          <span class="muted">
            {{ overrideCount ? `（已覆盖 ${overrideCount} 项）` : "（继承全局/角色）" }}
          </span>
        </p>
        <p v-else class="scope-desc muted">
          请先在「字幕」列表或底部时间轴中选中一条字幕，即可单独自定义该句样式。
        </p>
      </div>
    </div>

    <fieldset class="style-fields" :disabled="!canEditCurrentScope">
      <div class="style-group">
        <div class="style-group-head">
          <span>中文主字幕样式</span>
          <span class="muted mono">{{ effectiveStyle.target_font }} · {{ effectiveStyle.target_size }}px</span>
        </div>
        <div class="field-grid-3">
          <label>
            <span class="label-inline">中文字体 <span v-if="isOverridden('target_font')" class="ov-dot" title="已覆盖" /></span>
            <select
              :value="effectiveStyle.target_font"
              @change="applyPatch({ target_font: ($event.target as HTMLSelectElement).value })"
            >
              <option v-for="font in ZH_FONT_OPTIONS" :key="font.value" :value="font.value">
                {{ font.label }}
              </option>
            </select>
          </label>
          <label>
            <span class="label-inline">中文字号 <span v-if="isOverridden('target_size')" class="ov-dot" title="已覆盖" /></span>
            <input
              type="number"
              min="16"
              max="200"
              :value="effectiveStyle.target_size"
              @change="updateNumber('target_size', $event, true)"
            />
          </label>
          <label>
            <span class="label-inline">文本粗细 <span v-if="isOverridden('target_weight')" class="ov-dot" title="已覆盖" /></span>
            <select
              :value="effectiveStyle.target_weight"
              @change="applyPatch({ target_weight: Number(($event.target as HTMLSelectElement).value) })"
            >
              <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
                {{ w.label }}
              </option>
            </select>
          </label>
        </div>
        <div class="color-field">
          <span class="field-label label-inline">
            中文字体颜色 <span v-if="isOverridden('target_color')" class="ov-dot" title="已覆盖" />
          </span>
          <div class="color-row">
            <input
              class="color-picker"
              type="color"
              :value="effectiveStyle.target_color"
              aria-label="中文字体颜色"
              @input="applyPatch({ target_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="mono muted">{{ effectiveStyle.target_color.toUpperCase() }}</span>
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="swatch-btn"
              :class="{ 'is-active': effectiveStyle.target_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`设置中文颜色为 ${hex}`"
              @click="applyPatch({ target_color: hex })"
            />
          </div>
        </div>
      </div>

      <div class="style-group">
        <div class="style-group-head">
          <span>日文副字幕样式</span>
          <span class="muted mono">{{ effectiveStyle.source_font }} · {{ effectiveStyle.source_size }}px</span>
        </div>
        <div class="field-grid-3">
          <label>
            <span class="label-inline">日文字体 <span v-if="isOverridden('source_font')" class="ov-dot" title="已覆盖" /></span>
            <select
              :value="effectiveStyle.source_font"
              @change="applyPatch({ source_font: ($event.target as HTMLSelectElement).value })"
            >
              <option v-for="font in JA_FONT_OPTIONS" :key="font.value" :value="font.value">
                {{ font.label }}
              </option>
            </select>
          </label>
          <label>
            <span class="label-inline">日文字号 <span v-if="isOverridden('source_size')" class="ov-dot" title="已覆盖" /></span>
            <input
              type="number"
              min="12"
              max="200"
              :value="effectiveStyle.source_size"
              @change="updateNumber('source_size', $event, true)"
            />
          </label>
          <label>
            <span class="label-inline">文本粗细 <span v-if="isOverridden('source_weight')" class="ov-dot" title="已覆盖" /></span>
            <select
              :value="effectiveStyle.source_weight"
              @change="applyPatch({ source_weight: Number(($event.target as HTMLSelectElement).value) })"
            >
              <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
                {{ w.label }}
              </option>
            </select>
          </label>
        </div>
        <div class="color-field">
          <span class="field-label label-inline">
            日文字体颜色 <span v-if="isOverridden('source_color')" class="ov-dot" title="已覆盖" />
          </span>
          <div class="color-row">
            <input
              class="color-picker"
              type="color"
              :value="effectiveStyle.source_color"
              aria-label="日文字体颜色"
              @input="applyPatch({ source_color: ($event.target as HTMLInputElement).value }, false)"
            />
            <span class="mono muted">{{ effectiveStyle.source_color.toUpperCase() }}</span>
            <button
              v-for="hex in COLOR_SWATCHES"
              :key="hex"
              type="button"
              class="swatch-btn"
              :class="{ 'is-active': effectiveStyle.source_color.toUpperCase() === hex }"
              :style="{ background: hex }"
              :aria-label="`设置日文颜色为 ${hex}`"
              @click="applyPatch({ source_color: hex })"
            />
          </div>
        </div>
      </div>

      <div class="style-group">
        <div class="style-group-head">
          <span>位置、底框与标点规则</span>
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

        <label class="toggle-row">
          <span class="label-inline">
            显示字幕底框
            <span v-if="isOverridden('show_box')" class="ov-dot" title="已覆盖" />
            <InfoTip text="开启后将在画面预览、FFmpeg 验收帧与压制视频中渲染半透明深色背景底框" />
          </span>
          <input
            type="checkbox"
            :checked="effectiveStyle.show_box"
            @change="applyPatch({ show_box: ($event.target as HTMLInputElement).checked })"
          />
        </label>

        <div class="field-grid">
          <label>
            <span class="label-inline">
              底部锚点
              <span v-if="isOverridden('bottom_anchor')" class="ov-dot" title="已覆盖" />
              <InfoTip text="从画面顶部计，也可直接在视频画面上拖动字幕块调整" />
              <output class="mono">{{ effectiveStyle.bottom_anchor }}%</output>
            </span>
            <input
              type="range"
              min="50"
              max="99"
              :value="effectiveStyle.bottom_anchor"
              @input="updateNumber('bottom_anchor', $event, false)"
            />
          </label>
          <label :class="{ muted: !effectiveStyle.show_box }">
            <span class="label-inline">
              底框不透明度
              <span v-if="isOverridden('box_opacity')" class="ov-dot" title="已覆盖" />
              <output class="mono">{{ effectiveStyle.show_box ? `${effectiveStyle.box_opacity}%` : "已关闭" }}</output>
            </span>
            <input
              type="range"
              min="0"
              max="100"
              :disabled="!effectiveStyle.show_box"
              :value="effectiveStyle.box_opacity"
              @input="updateNumber('box_opacity', $event, false)"
            />
          </label>
        </div>

        <div class="field-grid">
          <label>
            <span class="label-inline">
              描边宽度
              <span v-if="isOverridden('outline_width')" class="ov-dot" title="已覆盖" />
              <output class="mono">{{ effectiveStyle.outline_width }}px</output>
            </span>
            <input
              type="range"
              min="0"
              max="5"
              :value="effectiveStyle.outline_width"
              @input="updateNumber('outline_width', $event, false)"
            />
          </label>
          <label>
            <span class="label-inline">
              左右安全边距
              <span v-if="isOverridden('safe_margin_pct')" class="ov-dot" title="已覆盖" />
              <output class="mono">{{ effectiveStyle.safe_margin_pct }}%</output>
            </span>
            <input
              type="range"
              min="2"
              max="15"
              :value="effectiveStyle.safe_margin_pct"
              @input="updateNumber('safe_margin_pct', $event, false)"
            />
          </label>
        </div>

        <label class="toggle-row">
          <span class="label-inline">
            仅去掉句末句号「。」
            <span v-if="isOverridden('strip_trailing_period')" class="ov-dot" title="已覆盖" />
            <InfoTip text="只清理文本末尾的句号，保留句中句号、问号与省略号" />
          </span>
          <input
            type="checkbox"
            :checked="effectiveStyle.strip_trailing_period"
            @change="applyPatch({ strip_trailing_period: ($event.target as HTMLInputElement).checked })"
          />
        </label>
      </div>
    </fieldset>
  </section>
</template>

<style scoped>
.style-pane {
  display: grid;
  gap: 12px;
}
.scope-bar {
  display: grid;
  gap: 8px;
}
.scope-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.scope-desc {
  font-size: 12px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.scope-target {
  display: grid;
  gap: 4px;
}
.reset-link {
  border: 0;
  background: transparent;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  cursor: pointer;
}
.reset-link:hover {
  background: var(--accent-subtle);
}
.style-fields {
  border: 0;
  padding: 0;
  margin: 0;
  display: grid;
  gap: 12px;
}
.style-fields:disabled {
  opacity: 0.5;
}
.style-group {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 12px;
  display: grid;
  gap: 10px;
  background: var(--subtle);
}
.field-grid-3 {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 0.8fr) minmax(0, 0.9fr);
  gap: 8px;
}
.style-group-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  font-weight: 600;
}
.ov-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  display: inline-block;
  flex-shrink: 0;
}
.color-field {
  display: grid;
  gap: 6px;
}
.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}
.color-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.color-picker {
  width: 32px;
  height: 32px;
  min-height: 32px;
  padding: 2px;
  cursor: pointer;
}
.swatch-btn {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: 1px solid rgba(0, 0, 0, 0.2);
  padding: 0;
  cursor: pointer;
}
.swatch-btn.is-active {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: #fff;
  font-size: 12px;
  font-weight: 400;
}
.toggle-row input {
  width: 16px;
  height: 16px;
  min-height: 16px;
  accent-color: var(--accent);
}
</style>
