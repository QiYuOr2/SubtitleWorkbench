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
  <header class="topbar">
    <div class="topbar-left">
      <div class="brand">
        <span class="brand-icon"><UiIcon name="Subtitles" /></span>
        <span>字幕工作台</span>
      </div>
      <span class="divider-v" aria-hidden="true" />
      <select
        v-if="projects.length"
        class="project-select"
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
        class="btn outline sm"
        type="button"
        :disabled="busy"
        @click="emit('openNew')"
      >
        <UiIcon name="Plus" /> 新建
      </button>
      <span
        v-if="project && view === 'project'"
        class="save-status mono"
        :class="{ 'is-dirty': dirty, muted: !dirty }"
        role="status"
      >
        {{ dirty ? `未保存 · r${project.revision}` : `已保存 · r${project.revision}` }}
      </span>
    </div>

    <div class="topbar-right">
      <template v-if="project && view === 'project'">
        <button
          class="btn outline sm"
          type="button"
          :disabled="busy || hasActiveJob"
          @click="emit('transcribe')"
        >
          <UiIcon name="AudioLines" /> {{ hasActiveJob ? "任务运行中…" : "提取并识别" }}
        </button>
        <button
          class="btn outline sm"
          type="button"
          :disabled="busy || hasActiveJob || !project.cues.length"
          @click="emit('translate')"
        >
          自动翻译
        </button>
        <button
          class="btn ghost sm"
          type="button"
          :disabled="!canUndo || busy"
          title="撤销"
          @click="emit('undo')"
        >
          撤销
        </button>
        <button
          class="btn ghost sm"
          type="button"
          :disabled="!canRedo || busy"
          title="重做"
          @click="emit('redo')"
        >
          重做
        </button>
        <span class="divider-v" aria-hidden="true" />
        <button
          class="btn outline sm"
          type="button"
          :disabled="!dirty || busy"
          @click="emit('save')"
        >
          保存
        </button>
      </template>
      <button
        class="btn ghost sm"
        type="button"
        :disabled="busy"
        :aria-pressed="view === 'settings'"
        @click="emit('openSettings')"
      >
        <UiIcon name="Settings" /> 设置
      </button>
      <button
        v-if="project && view === 'project'"
        class="btn primary sm"
        type="button"
        :disabled="!project.cues.length || busy"
        @click="emit('exportAss')"
      >
        <UiIcon name="Download" /> 导出 ASS
      </button>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  height: 52px;
  padding: 0 16px;
  border-bottom: 1px solid var(--border);
  background: #fff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-shrink: 0;
}
.topbar-left,
.topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  white-space: nowrap;
}
.brand-icon {
  width: 28px;
  height: 28px;
  border-radius: var(--radius);
  color: #fff;
  background: var(--text);
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.divider-v {
  width: 1px;
  height: 20px;
  background: var(--border);
  flex-shrink: 0;
}
.project-select {
  width: auto;
  max-width: 220px;
  min-height: 32px;
  padding: 4px 10px;
  font-weight: 600;
  background: var(--subtle);
}
.save-status {
  font-size: 12px;
  white-space: nowrap;
}
.save-status.is-dirty {
  color: var(--warn-ink);
  font-weight: 500;
}
@media (max-width: 720px) {
  .topbar {
    height: auto;
    padding: 8px 12px;
    flex-wrap: wrap;
  }
}
</style>
