<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { api, type Project } from "./api";
import { formatSubtitleText, resolveEffectiveStyle, resolveSpeaker, timecode } from "./subtitles";
import UiIcon from "./UiIcon.vue";

const props = defineProps<{ project: Project; selectedID: string; mediaReloadKey: number; hasActiveJob: boolean }>();
const emit = defineEmits<{
  time: [milliseconds: number];
  updateAnchor: [anchor: number];
  generateProxy: [];
}>();

const player = ref<HTMLMediaElement>();
const videoFrame = ref<HTMLDivElement>();
const time = ref(0);
const failed = ref(false);
const playing = ref(false);
const muted = ref(false);
const loopCue = ref(false);
const speeds = [1, 0.75, 0.5] as const;
const speedIndex = ref(0);
const dragging = ref(false);
const previewMode = ref<"fast" | "libass">("fast");
const previewUrl = ref("");
const previewLoading = ref(false);
const previewError = ref("");

function revokePreview() {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value);
    previewUrl.value = "";
  }
}

async function fetchLibassFrame() {
  if (!hasVideo.value) return;
  previewLoading.value = true;
  previewError.value = "";
  try {
    const blob = await api.previewFrame(props.project.id, time.value);
    revokePreview();
    previewUrl.value = URL.createObjectURL(blob);
  } catch (failure) {
    previewError.value = failure instanceof Error ? failure.message : String(failure);
  } finally {
    previewLoading.value = false;
  }
}

function setPreviewMode(mode: "fast" | "libass") {
  previewMode.value = mode;
  if (mode === "libass") {
    player.value?.pause();
    void fetchLibassFrame();
  }
}

const hasVideo = computed(() => !!props.project.media.video_codec);
const duration = computed(() => props.project.media.duration_ms);
const selectedCue = computed(() =>
  props.project.cues.find((cue) => cue.id === props.selectedID),
);
const active = computed(() =>
  props.project.cues.find(
    (cue) => cue.display_start_ms <= time.value && time.value < cue.display_end_ms,
  ),
);
const videoStyle = computed(() => {
  const { width, height } = props.project.media;
  const ratio = width && height ? width / height : 16 / 9;
  return { aspectRatio: ratio, maxWidth: `${Math.round(460 * ratio)}px` };
});

const activeSpeakerProfile = computed(() =>
  active.value ? props.project.speakers?.find((sp) => sp.id === active.value?.speaker) : undefined,
);
const activeSpeaker = computed(() =>
  active.value ? resolveSpeaker(props.project.speakers, active.value.speaker) : { zhName: "", jaName: "" },
);
const effectiveStyle = computed(() =>
  resolveEffectiveStyle(
    props.project.style,
    activeSpeakerProfile.value?.style_override,
    active.value?.style_override,
  ),
);

const captionBoxStyle = computed(() => {
  const layout = effectiveStyle.value;
  const width = props.project.media.width || 1920;
  const shadow =
    layout.outline_width > 0
      ? `0 1px ${layout.outline_width + 2}px #000, 0 0 ${layout.outline_width + 1}px #000`
      : "none";
  const resolvedTargetColor =
    layout.use_speaker_color && activeSpeaker.value.color && !active.value?.style_override?.target_color
      ? activeSpeaker.value.color
      : layout.target_color;
  return {
    bottom: `${100 - layout.bottom_anchor}%`,
    ...(layout.box_mode === "fit"
      ? {
          left: "50%",
          right: "auto",
          transform: "translateX(-50%)",
          width: "fit-content",
          maxWidth: `${100 - layout.safe_margin_pct * 2}%`,
          padding: "5px 16px",
        }
      : {
          left: `${layout.safe_margin_pct}%`,
          right: `${layout.safe_margin_pct}%`,
          transform: "none",
          width: "auto",
          padding: "5px 12px",
        }),
    backgroundColor: layout.show_box ? `rgb(12 12 16 / ${(layout.box_opacity / 100).toFixed(2)})` : "transparent",
    "--target-size": `${(layout.target_size / width) * 100}cqw`,
    "--source-size": `${(layout.source_size / width) * 100}cqw`,
    "--target-font": `"${layout.target_font}", "Microsoft YaHei UI", sans-serif`,
    "--source-font": `"${layout.source_font}", "Yu Gothic UI", sans-serif`,
    "--target-color": resolvedTargetColor,
    "--source-color": layout.source_color,
    "--target-weight": String(layout.target_weight || 600),
    "--source-weight": String(layout.source_weight || 400),
    "--caption-shadow": shadow,
  };
});

const activeTargetText = computed(() => {
  if (!active.value) return "";
  const body = formatSubtitleText(active.value.target_text, effectiveStyle.value.strip_trailing_period);
  if (!body) return "";
  return effectiveStyle.value.show_speaker_prefix && activeSpeaker.value.zhName
    ? `${activeSpeaker.value.zhName}：${body}`
    : body;
});
const activeSourceText = computed(() => {
  if (!active.value) return "";
  const body = formatSubtitleText(active.value.source_text, effectiveStyle.value.strip_trailing_period);
  if (!body) return "";
  return effectiveStyle.value.show_speaker_prefix && activeSpeaker.value.jaName
    ? `${activeSpeaker.value.jaName}：${body}`
    : body;
});

let rafId: number | undefined;

function stopRaf() {
  if (rafId !== undefined) {
    cancelAnimationFrame(rafId);
    rafId = undefined;
  }
}

function tickPlayback() {
  if (!playing.value || !player.value || player.value.paused) {
    stopRaf();
    return;
  }
  updateTime();
  rafId = requestAnimationFrame(tickPlayback);
}

function onPlay() {
  playing.value = true;
  stopRaf();
  rafId = requestAnimationFrame(tickPlayback);
}

function onPauseOrEnd() {
  playing.value = false;
  stopRaf();
  updateTime();
}

onBeforeUnmount(() => {
  stopRaf();
  revokePreview();
});

function updateTime() {
  const ms = Math.round((player.value?.currentTime ?? 0) * 1000);
  if (
    loopCue.value &&
    selectedCue.value &&
    playing.value &&
    ms >= selectedCue.value.display_end_ms
  ) {
    seek(selectedCue.value.display_start_ms);
    return;
  }
  if (ms === time.value) return;
  time.value = ms;
  emit("time", time.value);
}

async function togglePlayback() {
  const media = player.value;
  if (!media) return;
  if (media.paused) {
    try {
      media.playbackRate = speeds[speedIndex.value];
      await media.play();
    } catch (error) {
      if (!(error instanceof DOMException && error.name === "AbortError")) failed.value = true;
    }
  } else {
    media.pause();
  }
}

function cycleSpeed() {
  speedIndex.value = (speedIndex.value + 1) % speeds.length;
  if (player.value) player.value.playbackRate = speeds[speedIndex.value];
}

function seek(milliseconds: number) {
  const ms = Math.max(0, Math.min(milliseconds, duration.value));
  if (player.value && !failed.value) player.value.currentTime = ms / 1000;
  time.value = ms;
  emit("time", ms);
}

function onAnchorPointerDown(event: PointerEvent) {
  dragging.value = true;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function onAnchorPointerMove(event: PointerEvent) {
  if (!dragging.value || !videoFrame.value) return;
  const rect = videoFrame.value.getBoundingClientRect();
  const pct = Math.round(((event.clientY - rect.top) / rect.height) * 100);
  emit("updateAnchor", Math.max(50, Math.min(99, pct)));
}

function onAnchorPointerUp() {
  dragging.value = false;
}

defineExpose({ seek });
</script>

<template>
  <section class="media-panel" aria-labelledby="preview-heading">
    <div class="section-heading">
      <div class="actions">
        <h2 id="preview-heading" class="pane-title">媒体预览</h2>
        <div v-if="hasVideo" class="seg-tabs" role="group" aria-label="预览模式">
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="previewMode === 'fast'"
            @click="setPreviewMode('fast')"
          >
            快播预览
          </button>
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="previewMode === 'libass'"
            @click="setPreviewMode('libass')"
          >
            FFmpeg 验收帧
          </button>
        </div>
        <button
          v-if="hasVideo && previewMode === 'libass'"
          type="button"
          class="btn outline sm"
          :disabled="previewLoading"
          @click="fetchLibassFrame"
        >
          {{ previewLoading ? "渲染中…" : "刷新当前帧" }}
        </button>
      </div>
      <span class="muted mono meta-text">
        {{
          hasVideo && project.media.width ? `${project.media.width} × ${project.media.height}` : ""
        }}<template v-if="hasVideo && project.media.width"> · </template>
        锚点 {{ effectiveStyle.bottom_anchor }}% · {{ timecode(duration, false) }}
      </span>
    </div>

    <div class="player-stage">
      <div v-if="hasVideo" ref="videoFrame" class="video-frame" :style="videoStyle">
        <video
          ref="player"
          playsinline
          preload="metadata"
          :src="`/api/media/${project.id}?v=${mediaReloadKey}`"
          :muted="muted"
          @timeupdate="updateTime"
          @play="onPlay"
          @pause="onPauseOrEnd"
          @ended="onPauseOrEnd"
          @error="failed = true"
        />
        <div
          v-if="active && !failed"
          class="caption-preview"
          :class="{ 'is-dragging': dragging, 'is-ja-top': effectiveStyle.order === 'ja-top' }"
          :style="captionBoxStyle"
          title="上下拖动可调整字幕底部锚点"
          @pointerdown="onAnchorPointerDown"
          @pointermove="onAnchorPointerMove"
          @pointerup="onAnchorPointerUp"
        >
          <template v-if="effectiveStyle.order === 'ja-top'">
            <span v-if="activeSourceText" class="caption-source">{{ activeSourceText }}</span>
            <span v-if="activeTargetText" class="caption-target">{{ activeTargetText }}</span>
          </template>
          <template v-else>
            <span v-if="activeTargetText" class="caption-target">{{ activeTargetText }}</span>
            <span v-if="activeSourceText" class="caption-source">{{ activeSourceText }}</span>
          </template>
        </div>
      </div>

      <div v-else class="audio-frame">
        <UiIcon name="AudioLines" />
        <span>{{ project.media.name }}</span>
        <audio
          ref="player"
          controls
          preload="metadata"
          :src="`/api/media/${project.id}?v=${mediaReloadKey}`"
          @timeupdate="updateTime"
          @play="onPlay"
          @pause="onPauseOrEnd"
          @ended="onPauseOrEnd"
          @error="failed = true"
        />
      </div>
    </div>

    <p v-if="previewError" class="message" role="alert"><UiIcon name="CircleAlert" />{{ previewError }}</p>
    <div v-if="failed" class="message" role="status">
      <UiIcon name="CircleAlert" />
      <span>浏览器无法直接解码此视频，可生成 H.264 审片代理（压制仍用原视频）。</span>
      <button
        v-if="hasVideo"
        class="btn outline sm"
        type="button"
        :disabled="hasActiveJob"
        @click="emit('generateProxy')"
      >
        {{ hasActiveJob ? "转码中…" : "生成审片代理" }}
      </button>
    </div>

    <div class="transport-bar">
      <div class="actions">
        <template v-if="hasVideo">
          <button
            class="btn outline sm icon-button"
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
            class="btn ghost sm icon-button"
            type="button"
            :disabled="failed"
            :aria-label="muted ? '取消静音' : '静音'"
            :title="muted ? '取消静音' : '静音'"
            @click="muted = !muted"
          >
            <UiIcon :name="muted ? 'VolumeX' : 'Volume2'" />
          </button>
          <button
            class="btn outline sm"
            :class="{ active: loopCue }"
            type="button"
            :disabled="!selectedCue"
            @click="loopCue = !loopCue"
          >
            循环当前句
          </button>
          <button
            class="btn outline sm mono"
            type="button"
            :disabled="failed"
            @click="cycleSpeed"
          >
            {{ speeds[speedIndex].toFixed(2).replace(/\.00$/, ".0") }}×
          </button>
        </template>
      </div>
      <span class="mono muted meta-text">
        <strong style="color: var(--text)">{{ timecode(time) }}</strong> / {{ timecode(duration) }}
      </span>
    </div>
  </section>
</template>

<style scoped>
.media-panel {
  padding: 12px 16px;
  background: var(--subtle);
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  min-height: 0;
}
.pane-title {
  font-size: 14px;
}
.meta-text {
  font-size: 12px;
}
.player-stage {
  flex: 1;
  min-height: 220px;
  display: grid;
  place-items: center;
  overflow: hidden;
  border-radius: 12px;
  background: #141416;
  padding: 10px;
}
.video-frame {
  position: relative;
  width: 100%;
  container-type: inline-size;
}
.libass-frame {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: contain;
  z-index: 4;
  background: #000;
}
video {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
}
.caption-preview {
  position: absolute;
  text-align: center;
  border-radius: 6px;
  padding: 4px 10px;
  border: 1px dashed rgb(255 255 255 / 0.24);
  cursor: ns-resize;
  user-select: none;
  white-space: pre-line;
  overflow-wrap: anywhere;
  text-shadow: var(--caption-shadow);
}
.caption-preview:hover,
.caption-preview.is-dragging {
  border-color: #9ea3ff;
}
.caption-preview span {
  display: block;
  line-height: 1.2;
}
.caption-target {
  font-family: var(--target-font);
  font-size: var(--target-size);
  color: var(--target-color);
  font-weight: var(--target-weight);
}
.caption-source {
  font-family: var(--source-font);
  font-size: var(--source-size);
  color: var(--source-color);
  font-weight: var(--source-weight);
}
.audio-frame {
  width: 100%;
  height: 200px;
  display: flex;
  justify-content: center;
  align-items: center;
  flex-direction: column;
  gap: 12px;
  color: #fff;
  padding: 16px;
  text-align: center;
  overflow-wrap: anywhere;
}
audio {
  width: min(100%, 360px);
}
.transport-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
@media (max-width: 960px) {
  .media-panel {
    border-right: 0;
    border-bottom: 1px solid var(--border);
  }
}
</style>
