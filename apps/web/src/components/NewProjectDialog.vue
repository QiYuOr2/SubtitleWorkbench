<script setup lang="ts">
import { ref } from "vue";
import { api } from "../api";
import UiIcon from "../UiIcon.vue";

defineProps<{
  busy: boolean;
  error: string;
}>();

const emit = defineEmits<{
  create: [name: string, mediaPath: string];
}>();

const dialog = ref<HTMLDialogElement>();
const name = ref("");
const mediaPath = ref("");
const picking = ref(false);
const pickError = ref("");

function open() {
  name.value = "";
  mediaPath.value = "";
  pickError.value = "";
  dialog.value?.showModal();
}

function close() {
  dialog.value?.close();
}

async function browseMedia() {
  if (picking.value) return;
  picking.value = true;
  pickError.value = "";
  try {
    const result = await api.pickPath("file", "media");
    if (result.path) mediaPath.value = result.path;
  } catch (failure) {
    pickError.value = failure instanceof Error ? failure.message : String(failure);
  } finally {
    picking.value = false;
  }
}

function submit() {
  emit("create", name.value, mediaPath.value);
}

defineExpose({ open, close });
</script>

<template>
  <dialog ref="dialog" aria-labelledby="new-title" @cancel="busy && $event.preventDefault()">
    <form class="dialog-form" @submit.prevent="submit">
      <div class="section-heading">
        <h2 id="new-title">新建项目</h2>
        <button
          class="btn ghost icon-button"
          type="button"
          :disabled="busy"
          aria-label="关闭"
          @click="close"
        >
          <UiIcon name="X" />
        </button>
      </div>
      <label>
        项目名称
        <input
          v-model="name"
          :disabled="busy"
          placeholder="默认使用媒体文件名"
          maxlength="80"
          autofocus
        />
      </label>
      <label>
        本机媒体路径
        <div class="path-field">
          <input
            v-model="mediaPath"
            :disabled="busy || picking"
            placeholder="例如 D:\Videos\clip.mp4"
            required
          />
          <button
            class="btn outline sm"
            type="button"
            :disabled="busy || picking"
            @click="browseMedia"
          >
            {{ picking ? "选择中…" : "浏览…" }}
          </button>
        </div>
      </label>
      <p v-if="error || pickError" class="message" role="alert">
        <UiIcon name="CircleAlert" />{{ error || pickError }}
      </p>
      <div class="actions dialog-actions">
        <button class="btn outline" type="button" :disabled="busy" @click="close">取消</button>
        <button class="btn primary" type="submit" :disabled="busy || picking">
          {{ busy ? "正在检测…" : "创建项目" }}
        </button>
      </div>
    </form>
  </dialog>
</template>
