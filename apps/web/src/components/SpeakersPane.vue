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
  <section class="grid" aria-labelledby="speakers-heading">
    <div class="section-head pb-3 border-b border-line">
      <h2 id="speakers-heading" class="text-12px font-semibold text-ink">角色与显示标识</h2>
      <button class="btn btn-outline btn-sm" type="button" @click="emit('addSpeaker')">
        <UiIcon name="Plus" /> 新增角色
      </button>
    </div>

    <div class="grid border-b border-line divide-y divide-line">
      <div class="flex items-center justify-between gap-2 py-2.5 text-12px text-ink">
        <span class="label-inline">
          在字幕前显示角色名
          <InfoTip text="开启后画面与导出的 ASS 会自动加上「中文名：」和「日文名：」前缀" />
        </span>
        <button
          type="button"
          role="switch"
          class="switch-track"
          :aria-checked="props.style.show_speaker_prefix"
          aria-label="在字幕前显示角色名"
          @click="emit('updateStyle', { show_speaker_prefix: !props.style.show_speaker_prefix })"
        >
          <span class="switch-thumb" :class="{ 'translate-x-3': props.style.show_speaker_prefix }" />
        </button>
      </div>

      <div class="flex items-center justify-between gap-2 py-2.5 text-12px text-ink">
        <span class="label-inline">
          中文字幕颜色跟随角色专属色
          <InfoTip text="开启后按下方角色配置的颜色渲染中文主字幕，关闭则统一使用样式页颜色" />
        </span>
        <button
          type="button"
          role="switch"
          class="switch-track"
          :aria-checked="props.style.use_speaker_color"
          aria-label="中文字幕颜色跟随角色专属色"
          @click="emit('updateStyle', { use_speaker_color: !props.style.use_speaker_color })"
        >
          <span class="switch-thumb" :class="{ 'translate-x-3': props.style.use_speaker_color }" />
        </button>
      </div>
    </div>

    <div v-if="props.speakers.length" class="grid divide-y divide-line">
      <div
        v-for="sp in props.speakers"
        :key="sp.id"
        class="grid grid-cols-[auto_minmax(0,1fr)_auto] sm:grid-cols-[auto_minmax(0,1fr)_minmax(0,1fr)_auto] items-center gap-2 py-2.5"
      >
        <div class="inline-flex items-center justify-center size-7.5 rounded-6px bg-subtle border border-transparent hover:border-field">
          <input
            class="color-swatch-input size-4 p-0 border-0 bg-transparent cursor-pointer"
            type="color"
            :value="sp.color || '#93C5FD'"
            :aria-label="`${sp.zh_name || sp.id} 专属颜色`"
            @input="emit('updateSpeaker', sp.id, { color: ($event.target as HTMLInputElement).value }, false)"
          />
        </div>
        <div class="fig-num">
          <span class="text-11px text-muted select-none shrink-0">中</span>
          <input
            class="w-full min-w-0 h-full border-0 p-0 bg-transparent text-12px text-ink outline-none placeholder:text-muted/70"
            :value="sp.zh_name"
            placeholder="例如 角色A"
            aria-label="中文显示名"
            @input="emit('updateSpeaker', sp.id, { zh_name: ($event.target as HTMLInputElement).value })"
          />
        </div>
        <div class="fig-num">
          <span class="text-11px text-muted select-none shrink-0">日</span>
          <input
            class="w-full min-w-0 h-full border-0 p-0 bg-transparent text-12px text-ink outline-none placeholder:text-muted/70"
            :value="sp.ja_name"
            placeholder="留空沿用中文名"
            aria-label="日文显示名"
            @input="emit('updateSpeaker', sp.id, { ja_name: ($event.target as HTMLInputElement).value })"
          />
        </div>
        <button
          class="btn btn-ghost btn-sm btn-icon-sm"
          type="button"
          aria-label="移除角色"
          title="移除角色"
          @click="emit('removeSpeaker', sp.id)"
        >
          <UiIcon name="Trash" />
        </button>
      </div>
    </div>

    <div v-else class="mt-3 bg-subtle rounded-6px px-3.5 py-5 text-center text-12px text-muted">
      暂无角色。点击右上角「新增角色」，或在设置中开启说话人分离后自动生成。
    </div>
  </section>
</template>
