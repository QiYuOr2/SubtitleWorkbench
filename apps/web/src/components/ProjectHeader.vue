<script setup lang="ts">
import type { Project, ProjectSummary } from "../api";
import UiIcon from "../UiIcon.vue";

defineProps<{
  projects: ProjectSummary[];
  project?: Project;
  view: "project" | "settings";
  busy: boolean;
  dirty: boolean;
  hasActiveJob: boolean;
  canUndo: boolean;
  canRedo: boolean;
}>();

const emit = defineEmits<{
  selectProject: [id: string];
  openNew: [];
  openSettings: [];
  transcribe: [];
  translate: [];
  undo: [];
  redo: [];
  save: [];
  exportAss: [];
}>();
</script>

<template>
  <header class="min-h-13 px-4 py-2 md:py-0 border-b border-line bg-white flex flex-wrap items-center justify-between gap-3 shrink-0">
    <div class="flex items-center gap-2 min-w-0">
      <div class="flex items-center gap-2 font-semibold whitespace-nowrap">
        <span class="size-7 rounded-lg text-white bg-ink grid place-items-center shrink-0">
          <UiIcon name="Subtitles" />
        </span>
        <span>字幕工作台</span>
      </div>
      <span class="w-px h-5 bg-line shrink-0" aria-hidden="true" />
      <select
        v-if="projects.length"
        class="h-8 max-w-55 px-2.5 rounded-lg border border-field bg-subtle text-13px font-semibold text-ink outline-none focus:border-accent disabled:opacity-50"
        aria-label="切换项目"
        :disabled="busy"
        :value="project?.id ?? ''"
        @change="emit('selectProject', ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="item in projects" :key="item.id" :value="item.id">
          {{ item.name }}
        </option>
      </select>
      <button
        class="btn btn-outline btn-sm"
        type="button"
        :disabled="busy"
        @click="emit('openNew')"
      >
        <UiIcon name="Plus" /> 新建
      </button>
      <span
        v-if="project && view === 'project'"
        class="text-12px whitespace-nowrap tabular-nums"
        :class="dirty ? 'text-warn-ink font-medium' : 'text-muted'"
        role="status"
      >
        {{ dirty ? `未保存 · r${project.revision}` : `已保存 · r${project.revision}` }}
      </span>
    </div>

    <div class="flex items-center gap-2 min-w-0 flex-wrap">
      <template v-if="project && view === 'project'">
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="busy || hasActiveJob"
          @click="emit('transcribe')"
        >
          <UiIcon name="AudioLines" /> {{ hasActiveJob ? "任务运行中…" : "提取并识别" }}
        </button>
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="busy || hasActiveJob || !project.cues.length"
          @click="emit('translate')"
        >
          自动翻译
        </button>
        <button
          class="btn btn-ghost btn-sm"
          type="button"
          :disabled="!canUndo || busy"
          title="撤销"
          @click="emit('undo')"
        >
          撤销
        </button>
        <button
          class="btn btn-ghost btn-sm"
          type="button"
          :disabled="!canRedo || busy"
          title="重做"
          @click="emit('redo')"
        >
          重做
        </button>
        <span class="w-px h-5 bg-line shrink-0" aria-hidden="true" />
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="!dirty || busy"
          @click="emit('save')"
        >
          保存
        </button>
      </template>
      <button
        class="btn btn-ghost btn-sm"
        :class="{ 'btn-active': view === 'settings' }"
        type="button"
        :disabled="busy"
        :aria-pressed="view === 'settings'"
        @click="emit('openSettings')"
      >
        <UiIcon name="Settings" /> 设置
      </button>
      <button
        v-if="project && view === 'project'"
        class="btn btn-primary btn-sm"
        type="button"
        :disabled="!project.cues.length || busy"
        @click="emit('exportAss')"
      >
        <UiIcon name="Download" /> 导出 ASS
      </button>
    </div>
  </header>
</template>
