<script setup lang="ts">
import type { SubtitleStyle } from "../api";
import { COLOR_SWATCHES, FONT_WEIGHT_OPTIONS, JA_FONT_OPTIONS, ZH_FONT_OPTIONS } from "../subtitles";
import InfoTip from "./InfoTip.vue";

const props = defineProps<{ style: SubtitleStyle }>();
const emit = defineEmits<{
  update: [patch: Partial<SubtitleStyle>, trackHistory?: boolean];
}>();

function updateNumber(
  key: "target_size" | "source_size" | "bottom_anchor" | "box_opacity" | "outline_width" | "safe_margin_pct",
  event: Event,
  trackHistory = false,
) {
  const value = (event.target as HTMLInputElement).valueAsNumber;
  if (!Number.isFinite(value)) return;
  emit("update", { [key]: Math.round(value) }, trackHistory);
}
</script>

<template>
  <section class="style-pane" aria-labelledby="style-heading">
    <h2 id="style-heading" class="sr-only">字幕样式</h2>

    <div class="style-group">
      <div class="style-group-head">
        <span>中文主字幕样式</span>
        <span class="muted mono">{{ props.style.target_font }} · {{ props.style.target_size }}px</span>
      </div>
      <div class="field-grid-3">
        <label>
          中文字体
          <select
            :value="props.style.target_font"
            @change="emit('update', { target_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in ZH_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
        </label>
        <label>
          中文字号（px）
          <input
            type="number"
            min="16"
            max="200"
            :value="props.style.target_size"
            @change="updateNumber('target_size', $event, true)"
          />
        </label>
        <label>
          文本粗细
          <select
            :value="props.style.target_weight"
            @change="emit('update', { target_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
        </label>
      </div>
      <div class="color-field">
        <span class="field-label">中文字体颜色</span>
        <div class="color-row">
          <input
            class="color-picker"
            type="color"
            :value="props.style.target_color"
            aria-label="中文字体颜色"
            @input="emit('update', { target_color: ($event.target as HTMLInputElement).value }, false)"
          />
          <span class="mono muted">{{ props.style.target_color.toUpperCase() }}</span>
          <button
            v-for="hex in COLOR_SWATCHES"
            :key="hex"
            type="button"
            class="swatch-btn"
            :class="{ 'is-active': props.style.target_color.toUpperCase() === hex }"
            :style="{ background: hex }"
            :aria-label="`设置中文颜色为 ${hex}`"
            @click="emit('update', { target_color: hex })"
          />
        </div>
      </div>
    </div>

    <div class="style-group">
      <div class="style-group-head">
        <span>日文副字幕样式</span>
        <span class="muted mono">{{ props.style.source_font }} · {{ props.style.source_size }}px</span>
      </div>
      <div class="field-grid-3">
        <label>
          日文字体
          <select
            :value="props.style.source_font"
            @change="emit('update', { source_font: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="font in JA_FONT_OPTIONS" :key="font.value" :value="font.value">
              {{ font.label }}
            </option>
          </select>
        </label>
        <label>
          日文字号（px）
          <input
            type="number"
            min="12"
            max="200"
            :value="props.style.source_size"
            @change="updateNumber('source_size', $event, true)"
          />
        </label>
        <label>
          文本粗细
          <select
            :value="props.style.source_weight"
            @change="emit('update', { source_weight: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="w in FONT_WEIGHT_OPTIONS" :key="w.value" :value="w.value">
              {{ w.label }}
            </option>
          </select>
        </label>
      </div>
      <div class="color-field">
        <span class="field-label">日文字体颜色</span>
        <div class="color-row">
          <input
            class="color-picker"
            type="color"
            :value="props.style.source_color"
            aria-label="日文字体颜色"
            @input="emit('update', { source_color: ($event.target as HTMLInputElement).value }, false)"
          />
          <span class="mono muted">{{ props.style.source_color.toUpperCase() }}</span>
          <button
            v-for="hex in COLOR_SWATCHES"
            :key="hex"
            type="button"
            class="swatch-btn"
            :class="{ 'is-active': props.style.source_color.toUpperCase() === hex }"
            :style="{ background: hex }"
            :aria-label="`设置日文颜色为 ${hex}`"
            @click="emit('update', { source_color: hex })"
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
            :aria-pressed="props.style.order === 'zh-top'"
            @click="emit('update', { order: 'zh-top' })"
          >
            中上 / 日下
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="props.style.order === 'ja-top'"
            @click="emit('update', { order: 'ja-top' })"
          >
            日上 / 中下
          </button>
        </div>
      </div>

      <label class="toggle-row">
        <span class="label-inline">
          显示字幕底框
          <InfoTip text="开启后将在画面预览、FFmpeg 验收帧与压制视频中渲染半透明深色背景底框" />
        </span>
        <input
          type="checkbox"
          :checked="props.style.show_box"
          @change="emit('update', { show_box: ($event.target as HTMLInputElement).checked })"
        />
      </label>

      <div class="field-grid">
        <label>
          <span class="label-inline">底部锚点 <InfoTip text="从画面顶部计，也可直接在视频画面上拖动字幕块调整" /> <output class="mono">{{ props.style.bottom_anchor }}%</output></span>
          <input
            type="range"
            min="50"
            max="99"
            :value="props.style.bottom_anchor"
            @input="updateNumber('bottom_anchor', $event, false)"
          />
        </label>
        <label :class="{ muted: !props.style.show_box }">
          底框不透明度 <output class="mono">{{ props.style.show_box ? `${props.style.box_opacity}%` : "已关闭" }}</output>
          <input
            type="range"
            min="0"
            max="100"
            :disabled="!props.style.show_box"
            :value="props.style.box_opacity"
            @input="updateNumber('box_opacity', $event, false)"
          />
        </label>
      </div>

      <div class="field-grid">
        <label>
          描边宽度 <output class="mono">{{ props.style.outline_width }}px</output>
          <input
            type="range"
            min="0"
            max="5"
            :value="props.style.outline_width"
            @input="updateNumber('outline_width', $event, false)"
          />
        </label>
        <label>
          左右安全边距 <output class="mono">{{ props.style.safe_margin_pct }}%</output>
          <input
            type="range"
            min="2"
            max="15"
            :value="props.style.safe_margin_pct"
            @input="updateNumber('safe_margin_pct', $event, false)"
          />
        </label>
      </div>

      <label class="toggle-row">
        <span class="label-inline">仅去掉句末句号「。」 <InfoTip text="只清理文本末尾的句号，保留句中句号、问号与省略号" /></span>
        <input
          type="checkbox"
          :checked="props.style.strip_trailing_period"
          @change="emit('update', { strip_trailing_period: ($event.target as HTMLInputElement).checked })"
        />
      </label>
    </div>
  </section>
</template>

<style scoped>
.style-pane {
  display: grid;
  gap: 12px;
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
