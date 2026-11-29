<script setup lang="ts">
import { computed, ref } from "vue";
import type { Project } from "./api";
import { timecode } from "./subtitles";
import UiIcon from "./UiIcon.vue";

const props = defineProps<{ project: Project; selectedID: string }>();
const emit = defineEmits<{ select: [id: string]; time: [milliseconds: number] }>();
const player = ref<HTMLMediaElement>();
const time = ref(0);
const failed = ref(false);
const playing = ref(false);
const muted = ref(false);
const hasVideo = computed(() => !!props.project.media.video_codec);
const duration = computed(() => props.project.media.duration_ms);
const active = computed(() =>
  props.project.cues.find(
    (cue) => cue.display_start_ms <= time.value && time.value < cue.display_end_ms,
  ),
);
const videoStyle = computed(() => {
  const { width, height } = props.project.media;
  const ratio = width && height ? width / height : 16 / 9;
  return { aspectRatio: ratio, maxWidth: `${Math.round(420 * ratio)}px` };
});
const captionStyle = computed(() => {
  const layout = props.project.style;
  const width = props.project.media.width || 1920;
  return {
    bottom: `${100 - layout.bottom_anchor}%`,
    "--target-size": `${(layout.target_size / width) * 100}cqw`,
    "--source-size": `${(layout.source_size / width) * 100}cqw`,
  };
});

function updateTime() {
  time.value = Math.round((player.value?.currentTime ?? 0) * 1000);
  emit("time", time.value);
}

async function togglePlayback() {
  const media = player.value;
  if (!media) return;
  if (media.paused) {
    try {
      await media.play();
    } catch (error) {
      if (!(error instanceof DOMException && error.name === "AbortError")) failed.value = true;
    }
  } else {
    media.pause();
  }
}

function seek(milliseconds: number) {
  const ms = Math.max(0, Math.min(milliseconds, duration.value));
  if (player.value && !failed.value) player.value.currentTime = ms / 1000;
  time.value = ms;
  emit("time", ms);
}

defineExpose({ seek });

function percent(ms: number) {
  return `${(Math.max(0, Math.min(ms, duration.value)) / duration.value) * 100}%`;
}
</script>

<template>
  <section class="media-panel" aria-labelledby="preview-heading">
    <div class="section-heading">
      <h2 id="preview-heading">媒体预览</h2>
      <span class="muted mono"
        >{{
          hasVideo && project.media.width ? `${project.media.width} × ${project.media.height}` : ""
        }}<template v-if="hasVideo && project.media.width"> · </template
        >{{ timecode(duration, false) }}</span
      >
    </div>
    <div class="player-stage">
      <div v-if="hasVideo" class="video-frame" :style="videoStyle">
        <video
          ref="player"
          playsinline
          preload="metadata"
          :src="`/api/media/${project.id}`"
          :muted="muted"
          @timeupdate="updateTime"
          @play="playing = true"
          @pause="playing = false"
          @ended="playing = false"
          @error="failed = true"
        />
        <div
          v-if="active && !failed"
          class="caption-preview"
          :style="captionStyle"
          aria-hidden="true"
        >
          <span v-if="active.target_text">{{ active.target_text }}</span>
          <span v-if="active.source_text" class="caption-source">{{ active.source_text }}</span>
        </div>
      </div>
      <div v-else class="audio-frame">
        <UiIcon name="AudioLines" />
        <span>{{ project.media.name }}</span>
        <audio
          ref="player"
          controls
          preload="metadata"
          :src="`/api/media/${project.id}`"
          @timeupdate="updateTime"
          @error="failed = true"
        />
      </div>
    </div>
    <p v-if="failed" class="muted" role="status">浏览器无法播放此文件，字幕仍可编辑。</p>
    <div class="timeline">
      <div class="timeline-labels mono">
        <div class="actions">
          <template v-if="hasVideo">
            <button
              class="btn ghost icon-button"
              type="button"
              :disabled="failed"
              :aria-label="playing ? '暂停' : '播放'"
              :title="playing ? '暂停' : '播放'"
              @click="togglePlayback"
            >
              <UiIcon :name="playing ? 'Pause' : 'Play'" />
            </button>
            <button
              v-if="project.media.audio_codec"
              class="btn ghost icon-button"
              type="button"
              :disabled="failed"
              :aria-label="muted ? '取消静音' : '静音'"
              :title="muted ? '取消静音' : '静音'"
              @click="muted = !muted"
            >
              <UiIcon :name="muted ? 'VolumeX' : 'Volume2'" />
            </button>
          </template>
          <span>{{ timecode(time) }}</span>
        </div>
        <span>{{ timecode(duration) }}</span>
      </div>
      <input
        type="range"
        aria-label="播放位置"
        min="0"
        :max="duration"
        step="1"
        :value="time"
        @input="seek(Number(($event.target as HTMLInputElement).value))"
      />
      <div class="cue-track" aria-label="字幕显示区间">
        <button
          v-for="cue in project.cues"
          v-show="cue.display_start_ms < duration"
          :key="cue.id"
          type="button"
          :class="{ 'track-selected': cue.id === selectedID }"
          :style="{
            left: percent(cue.display_start_ms),
            right: percent(duration - cue.display_end_ms),
          }"
          :title="cue.target_text || cue.source_text || timecode(cue.display_start_ms)"
          :aria-label="`跳转至 ${timecode(cue.display_start_ms)}`"
          @click="emit('select', cue.id)"
        />
      </div>
    </div>
  </section>
</template>
