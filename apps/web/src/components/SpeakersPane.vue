<script setup lang="ts">
import type { SpeakerProfile, SubtitleStyle } from "../api";
import InfoTip from "./InfoTip.vue";
import UiIcon from "../UiIcon.vue";

const props = defineProps<{
  speakers: SpeakerProfile[];
  style: SubtitleStyle;
}>();

const emit = defineEmits<{
  addSpeaker: [];
  updateSpeaker: [id: string, patch: Partial<SpeakerProfile>, trackHistory?: boolean];
  removeSpeaker: [id: string];
  updateStyle: [patch: Partial<SubtitleStyle>];
}>();
</script>

<template>
  <section class="speakers-pane" aria-labelledby="speakers-heading">
    <div class="section-heading">
      <h2 id="speakers-heading" class="pane-title">角色与显示标识</h2>
      <button class="btn outline sm" type="button" @click="emit('addSpeaker')">
        <UiIcon name="Plus" /> 新增角色
      </button>
    </div>

    <div class="toggles-group">
      <label class="toggle-row">
        <span class="label-inline">
          在字幕前显示角色名
          <InfoTip text="开启后画面与导出的 ASS 会自动加上「中文名：」和「日文名：」前缀" />
        </span>
        <input
          type="checkbox"
          :checked="props.style.show_speaker_prefix"
          @change="
            emit('updateStyle', {
              show_speaker_prefix: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>

      <label class="toggle-row">
        <span class="label-inline">
          中文字幕颜色跟随角色专属色
          <InfoTip text="开启后按下方角色配置的颜色渲染中文主字幕，关闭则统一使用样式页颜色" />
        </span>
        <input
          type="checkbox"
          :checked="props.style.use_speaker_color"
          @change="
            emit('updateStyle', {
              use_speaker_color: ($event.target as HTMLInputElement).checked,
            })
          "
        />
      </label>
    </div>

    <div v-if="props.speakers.length" class="speaker-list">
      <div v-for="sp in props.speakers" :key="sp.id" class="speaker-card">
        <input
          class="color-picker"
          type="color"
          :value="sp.color || '#93C5FD'"
          :aria-label="`${sp.zh_name || sp.id} 专属颜色`"
          @input="emit('updateSpeaker', sp.id, { color: ($event.target as HTMLInputElement).value }, false)"
        />
        <label>
          中文显示名
          <input
            :value="sp.zh_name"
            placeholder="例如 角色A"
            @input="emit('updateSpeaker', sp.id, { zh_name: ($event.target as HTMLInputElement).value })"
          />
        </label>
        <label>
          日文显示名
          <input
            :value="sp.ja_name"
            placeholder="留空则沿用中文名"
            @input="emit('updateSpeaker', sp.id, { ja_name: ($event.target as HTMLInputElement).value })"
          />
        </label>
        <button
          class="btn ghost sm icon-button remove-btn"
          type="button"
          aria-label="移除角色"
          title="移除角色"
          @click="emit('removeSpeaker', sp.id)"
        >
          <UiIcon name="Trash" />
        </button>
      </div>
    </div>

    <div v-else class="empty-speakers muted">
      暂无角色。点击右上角「新增角色」，或在设置中开启说话人分离后自动生成。
    </div>
  </section>
</template>

<style scoped>
.speakers-pane {
  display: grid;
  gap: 12px;
}
.pane-title {
  font-size: 14px;
}
.toggles-group {
  display: grid;
  gap: 8px;
}
.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--subtle);
  font-size: 12px;
  font-weight: 400;
}
.toggle-row input {
  width: 16px;
  height: 16px;
  min-height: 16px;
  accent-color: var(--accent);
}
.speaker-list {
  display: grid;
  gap: 8px;
}
.speaker-card {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 10px 12px;
  background: var(--subtle);
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr) auto;
  align-items: end;
  gap: 10px;
}
.color-picker {
  width: 32px;
  height: 34px;
  min-height: 34px;
  padding: 2px;
  cursor: pointer;
}
.remove-btn {
  margin-bottom: 2px;
}
.empty-speakers {
  background: var(--subtle);
  border-radius: var(--radius);
  padding: 20px 14px;
  text-align: center;
  font-size: 13px;
}
@media (max-width: 640px) {
  .speaker-card {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
}
</style>
