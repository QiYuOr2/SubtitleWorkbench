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
    const blob = await api.previewFrame(props.project.id, time.value, {
      style: props.project.style,
      speakers: props.project.speakers,
      cues: props.project.cues,
    });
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
  return { aspectRatio: `${ratio}`, width: `min(100%, calc((100vh - 325px) * ${ratio}))`, containerType: "inline-size" as const };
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
  const shadow =
    layout.outline_width > 0
      ? `0 1px ${layout.outline_width + 2}px #000, 0 0 ${layout.outline_width + 1}px #000`
      : "none";
  return {
    bottom: `${100 - layout.bottom_anchor}%`,
    ...(layout.box_mode === "fit"
      ? {
          left: `${layout.safe_margin_pct}%`,
          right: `${layout.safe_margin_pct}%`,
          marginInline: "auto",
          width: "fit-content",
          padding: "0.7cqw 1.4cqw",
        }
      : {
          left: `${layout.safe_margin_pct}%`,
          right: `${layout.safe_margin_pct}%`,
          marginInline: "0",
          width: "auto",
          padding: "0.7cqw 1.0cqw",
        }),
    backgroundColor: layout.show_box ? `rgb(0 0 0 / ${(layout.box_opacity / 100).toFixed(2)})` : "transparent",
    textShadow: shadow,
  };
});

const targetLineStyle = computed(() => {
  const layout = effectiveStyle.value;
  const width = props.project.media.width || 1920;
  const resolvedTargetColor =
    layout.use_speaker_color && activeSpeaker.value.color && !active.value?.style_override?.target_color
      ? activeSpeaker.value.color
      : layout.target_color;
  return {
    fontFamily: `"${layout.target_font}", "Microsoft YaHei UI", sans-serif`,
    fontSize: `${((layout.target_size * 0.78) / width) * 100}cqw`,
    color: resolvedTargetColor,
    fontWeight: String(layout.target_weight || 600),
  };
});

const sourceLineStyle = computed(() => {
  const layout = effectiveStyle.value;
  const width = props.project.media.width || 1920;
  return {
    fontFamily: `"${layout.source_font}", "Yu Gothic UI", sans-serif`,
    fontSize: `${((layout.source_size * 0.78) / width) * 100}cqw`,
    color: layout.source_color,
    fontWeight: String(layout.source_weight || 400),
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

defineExpose({ seek, togglePlayback });
</script>

<template>
  <section
    class="px-4 py-3 bg-subtle border-b lg:border-b-0 lg:border-r border-line flex flex-col gap-2.5 min-w-0 min-h-0"
    aria-labelledby="preview-heading"
  >
    <div class="section-head">
      <div class="actions-row">
        <h2 id="preview-heading" class="text-14px font-semibold">媒体预览</h2>
        <div v-if="hasVideo" class="seg-tabs" role="group" aria-label="预览模式">
          <button
            type="button"
            class="seg-tab"
            :aria-pressed="previewMode === 'fast'"
            @click="setPreviewMode('fast')"
          >
            预览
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
          class="btn btn-outline btn-sm"
          :disabled="previewLoading"
          @click="fetchLibassFrame"
        >
          {{ previewLoading ? "渲染中…" : "刷新当前帧" }}
        </button>
      </div>
      <span class="text-muted tabular-nums text-12px">
        {{
          hasVideo && project.media.width ? `${project.media.width} × ${project.media.height}` : ""
        }}<template v-if="hasVideo && project.media.width"> · </template>
        锚点 {{ effectiveStyle.bottom_anchor }}% · {{ timecode(duration, false) }}
      </span>
    </div>

    <div class="flex-1 min-h-55 grid place-items-center overflow-hidden rounded-xl bg-[#141416] p-2.5">
      <div v-if="hasVideo" ref="videoFrame" class="relative w-full" :style="videoStyle">
        <video
          ref="player"
          class="absolute inset-0 block size-full"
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
        <img
          v-if="previewMode === 'libass' && previewUrl"
          :src="previewUrl"
          alt="FFmpeg 验收帧"
          class="absolute inset-0 size-full object-contain z-4 bg-black"
        />
        <div
          v-if="active && !failed && previewMode === 'fast'"
          class="absolute text-center border border-dashed cursor-ns-resize select-none whitespace-pre-line break-words hover:border-[#9ea3ff]"
          :class="dragging ? 'border-[#9ea3ff]' : 'border-white/24'"
          :style="captionBoxStyle"
          title="上下拖动可调整字幕底部锚点"
          @pointerdown="onAnchorPointerDown"
          @pointermove="onAnchorPointerMove"
          @pointerup="onAnchorPointerUp"
        >
          <template v-if="effectiveStyle.order === 'ja-top'">
            <span v-if="activeSourceText" class="block leading-[1.2]" :style="sourceLineStyle">{{ activeSourceText }}</span>
            <span v-if="activeTargetText" class="block leading-[1.2]" :style="targetLineStyle">{{ activeTargetText }}</span>
          </template>
          <template v-else>
            <span v-if="activeTargetText" class="block leading-[1.2]" :style="targetLineStyle">{{ activeTargetText }}</span>
            <span v-if="activeSourceText" class="block leading-[1.2]" :style="sourceLineStyle">{{ activeSourceText }}</span>
          </template>
        </div>
      </div>

      <div v-else class="w-full h-50 flex flex-col justify-center items-center gap-3 text-white p-4 text-center break-words">
        <UiIcon name="AudioLines" />
        <span>{{ project.media.name }}</span>
        <audio
          ref="player"
          class="w-[min(100%,360px)]"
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

    <p v-if="previewError" class="msg-box" role="alert"><UiIcon name="CircleAlert" />{{ previewError }}</p>
    <div v-if="failed" class="msg-box" role="status">
      <UiIcon name="CircleAlert" />
      <span>浏览器无法直接解码此视频，可生成 H.264 审片代理（压制仍用原视频）。</span>
      <button
        v-if="hasVideo"
        class="btn btn-outline btn-sm"
        type="button"
        :disabled="hasActiveJob"
        @click="emit('generateProxy')"
      >
        {{ hasActiveJob ? "转码中…" : "生成审片代理" }}
      </button>
    </div>

    <div class="flex items-center justify-between gap-2 flex-wrap">
      <div class="actions-row">
        <template v-if="hasVideo">
          <button
            class="btn btn-outline btn-sm btn-icon-sm"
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
            class="btn btn-ghost btn-sm btn-icon-sm"
            type="button"
            :disabled="failed"
            :aria-label="muted ? '取消静音' : '静音'"
            :title="muted ? '取消静音' : '静音'"
            @click="muted = !muted"
          >
            <UiIcon :name="muted ? 'VolumeX' : 'Volume2'" />
          </button>
          <button
            class="btn btn-outline btn-sm"
            :class="{ 'btn-active': loopCue }"
            type="button"
            :disabled="!selectedCue"
            @click="loopCue = !loopCue"
          >
            循环当前句
          </button>
          <button
            class="btn btn-outline btn-sm tabular-nums"
            type="button"
            :disabled="failed"
            @click="cycleSpeed"
          >
            {{ speeds[speedIndex].toFixed(2).replace(/\.00$/, ".0") }}×
          </button>
        </template>
      </div>
      <span class="tabular-nums text-muted text-12px">
        <strong class="text-ink font-semibold">{{ timecode(time) }}</strong> / {{ timecode(duration) }}
      </span>
    </div>
  </section>
</template>
