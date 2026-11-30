<script setup lang="ts">
import { onMounted, ref } from "vue";
import { api, type Settings, type ToolStatus } from "./api";
import UiIcon from "./UiIcon.vue";

const settings = ref<Settings>();
const tools = ref<ToolStatus[]>([]);
const busy = ref(false);
const picking = ref<"" | "ffmpeg" | "ffprobe">("");
const error = ref("");
const feedback = ref("");

onMounted(async () => {
  try {
    settings.value = await api.settings();
  } catch (failure) {
    error.value = String((failure as Error).message);
  }
});

async function browseTool(field: "ffmpeg" | "ffprobe") {
  if (!settings.value || busy.value || picking.value) return;
  picking.value = field;
  error.value = "";
  try {
    const result = await api.pickPath("file", "exe");
    if (result.path) {
      settings.value[field] = result.path;
      tools.value = [];
      feedback.value = "";
    }
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : String(failure);
  } finally {
    picking.value = "";
  }
}

async function submit(action: "save" | "check") {
  if (!settings.value) return;
  busy.value = true;
  error.value = "";
  feedback.value = "";
  try {
    if (action === "save") {
      settings.value = await api.saveSettings(settings.value);
      feedback.value = "设置已保存";
    } else {
      tools.value = await api.checkTools(settings.value);
    }
  } catch (failure) {
    error.value = String((failure as Error).message);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="settings-page">
    <h1>设置</h1>
    <p v-if="error" class="message" role="alert"><UiIcon name="CircleAlert" />{{ error }}</p>
    <form v-if="settings" @submit.prevent="submit('save')">
      <h2>媒体工具</h2>
      <label>
        FFmpeg
        <div class="path-field">
          <input
            v-model="settings.ffmpeg"
            placeholder="留空则使用 PATH"
            :disabled="busy || picking === 'ffmpeg'"
            @input="
              tools = [];
              feedback = '';
            "
          />
          <button
            class="btn outline sm"
            type="button"
            :disabled="busy || !!picking"
            @click="browseTool('ffmpeg')"
          >
            {{ picking === "ffmpeg" ? "选择中…" : "浏览…" }}
          </button>
        </div>
      </label>
      <label>
        ffprobe
        <div class="path-field">
          <input
            v-model="settings.ffprobe"
            placeholder="留空则使用 PATH"
            :disabled="busy || picking === 'ffprobe'"
            @input="
              tools = [];
              feedback = '';
            "
          />
          <button
            class="btn outline sm"
            type="button"
            :disabled="busy || !!picking"
            @click="browseTool('ffprobe')"
          >
            {{ picking === "ffprobe" ? "选择中…" : "浏览…" }}
          </button>
        </div>
      </label>
      <div class="actions">
        <button class="btn outline" type="button" :disabled="busy || !!picking" @click="submit('check')">
          检测工具
        </button>
        <button class="btn primary" type="submit" :disabled="busy || !!picking">保存设置</button>
        <span class="muted" role="status">{{ feedback }}</span>
      </div>
      <dl v-if="tools.length" class="tool-results">
        <div v-for="tool in tools" :key="tool.name">
          <dt>{{ tool.name }}</dt>
          <dd>{{ tool.version || tool.error }}</dd>
          <dd v-if="tool.path" class="muted mono">{{ tool.path }}</dd>
        </div>
      </dl>
    </form>
  </div>
</template>
