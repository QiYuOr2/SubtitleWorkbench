<script setup lang="ts">
import AudioLines from "kubai-icons-vue/line/icons/audio-lines";
import CircleAlert from "kubai-icons-vue/line/icons/circle-alert";
import Download from "kubai-icons-vue/line/icons/download";
import Film from "kubai-icons-vue/line/icons/film";
import Folder from "kubai-icons-vue/line/icons/folder";
import Pause from "kubai-icons-vue/line/icons/pause";
import Play from "kubai-icons-vue/line/icons/play";
import Plus from "kubai-icons-vue/line/icons/plus";
import Settings from "kubai-icons-vue/line/icons/settings";
import Subtitles from "kubai-icons-vue/line/icons/subtitles";
import Trash from "kubai-icons-vue/line/icons/trash";
import Upload from "kubai-icons-vue/line/icons/upload";
import Volume2 from "kubai-icons-vue/line/icons/volume-2";
import VolumeX from "kubai-icons-vue/line/icons/volume-x";
import X from "kubai-icons-vue/line/icons/x";

const icons = {
  AudioLines,
  CircleAlert,
  Download,
  Film,
  Folder,
  Pause,
  Play,
  Plus,
  Settings,
  Subtitles,
  Trash,
  Upload,
  Volume2,
  VolumeX,
  X,
};
defineProps<{ name: keyof typeof icons }>();
</script>

<template>
  <span class="ui-icon inline-flex items-center justify-center size-5 shrink-0 leading-none [&_svg]:block" aria-hidden="true">
    <component :is="icons[name]" :size="18" :stroke-width="1.5" trigger="none" />
  </span>
</template>
