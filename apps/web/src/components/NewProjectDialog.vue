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
  <dialog
    ref="dialog"
    class="m-auto w-[min(460px,calc(100vw-32px))] p-5 rounded-xl border border-line bg-white text-ink shadow-[0_18px_48px_rgb(0_0_0/0.16)]"
    aria-labelledby="new-title"
    @cancel="busy && $event.preventDefault()"
  >
    <form class="grid gap-3.5" @submit.prevent="submit">
      <div class="section-head">
        <h2 id="new-title" class="text-18px font-semibold">新建项目</h2>
        <button
          class="btn btn-ghost btn-icon"
          type="button"
          :disabled="busy"
          aria-label="关闭"
          @click="close"
        >
          <UiIcon name="X" />
        </button>
      </div>
      <label class="field-label">
        项目名称
        <input
          v-model="name"
          class="field-control"
          :disabled="busy"
          placeholder="默认使用媒体文件名"
          maxlength="80"
          autofocus
        />
      </label>
      <label class="field-label">
        本机媒体路径
        <div class="flex items-center gap-2">
          <input
            v-model="mediaPath"
            class="field-control"
            :disabled="busy || picking"
            placeholder="例如 D:\Videos\clip.mp4"
            required
          />
          <button
            class="btn btn-outline btn-sm shrink-0"
            type="button"
            :disabled="busy || picking"
            @click="browseMedia"
          >
            {{ picking ? "选择中…" : "浏览…" }}
          </button>
        </div>
      </label>
      <p v-if="error || pickError" class="msg-box" role="alert">
        <UiIcon name="CircleAlert" />{{ error || pickError }}
      </p>
      <div class="actions-row justify-end pt-1">
        <button class="btn btn-outline" type="button" :disabled="busy" @click="close">取消</button>
        <button class="btn btn-primary" type="submit" :disabled="busy || picking">
          {{ busy ? "正在检测…" : "创建项目" }}
        </button>
      </div>
    </form>
  </dialog>
</template>
