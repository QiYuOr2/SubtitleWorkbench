<script setup lang="ts">
import type { Export, Job } from "../api";
import UiIcon from "../UiIcon.vue";

defineProps<{
  projectId: string;
  exports: Export[];
  jobs: Job[];
  hasVideo: boolean;
  hasCues: boolean;
  hasActiveJob: boolean;
}>();

const emit = defineEmits<{
  cancelJob: [];
  burnVideo: [];
  deleteProject: [];
}>();

const statusText: Record<string, string> = {
  queued: "排队中",
  running: "运行中",
  validating: "校验中",
  succeeded: "已完成",
  failed: "失败",
  cancelling: "取消中",
  cancelled: "已取消",
  interrupted: "已中断",
};
</script>

<template>
  <section class="export-pane" aria-labelledby="exports-heading">
    <div class="group-block">
      <div class="section-heading">
        <h2 class="pane-title">后台任务与压制</h2>
        <button
          class="btn primary sm"
          type="button"
          :disabled="!hasVideo || !hasCues || hasActiveJob"
          @click="emit('burnVideo')"
        >
          压制成品视频
        </button>
      </div>
      <p v-if="!jobs.length" class="muted">暂无识别或处理任务</p>
      <ul v-else class="job-list">
        <li v-for="item in jobs" :key="item.id" class="job-item">
          <div class="job-head">
            <strong>{{ item.kind === "transcribe" ? "提取并识别" : item.kind === "translate" ? "自动翻译" : item.kind === "burn" ? "压制成品视频" : item.kind === "proxy" ? "生成审片代理" : item.kind }}</strong>
            <span class="job-badge" :class="`st-${item.status}`">
              {{ statusText[item.status] || item.status }}
            </span>
          </div>
          <p class="job-msg">{{ item.message }}</p>
          <div
            v-if="item.status === 'queued' || item.status === 'running' || item.status === 'validating'"
            class="job-bar-track"
          >
            <div
              class="job-bar-fill"
              :style="{ width: `${Math.max(6, item.progress || 0)}%` }"
            />
          </div>
          <div class="job-meta">
            <time class="muted mono" :datetime="item.updated_at">
              {{ new Date(item.updated_at).toLocaleString() }}
            </time>
            <button
              v-if="item.status === 'queued' || item.status === 'running'"
              class="btn outline sm"
              type="button"
              @click="emit('cancelJob')"
            >
              取消任务
            </button>
          </div>
          <details v-if="item.log" class="job-log-details">
            <summary class="muted">查看运行日志</summary>
            <pre class="job-log mono">{{ item.log }}</pre>
          </details>
        </li>
      </ul>
    </div>

    <div class="group-block">
      <h2 id="exports-heading" class="pane-title">ASS 导出记录</h2>
      <p v-if="!exports.length" class="muted">暂无导出记录</p>
      <ul v-else class="export-list">
        <li v-for="record in exports" :key="record.id">
          <a class="export-link" :href="`/api/exports/${record.id}`" download>
            <UiIcon name="Download" /><span>{{ record.name }}</span>
          </a>
          <time class="muted mono" :datetime="record.created_at">
            修订 r{{ record.revision }} · {{ new Date(record.created_at).toLocaleString() }}
          </time>
        </li>
      </ul>
    </div>

    <div class="group-block project-manage">
      <h2 class="pane-title">项目归档与管理</h2>
      <div class="actions">
        <a class="btn outline sm" :href="`/api/projects/${projectId}/bundle`" download>
          <UiIcon name="Download" /> 导出项目包 (JSON)
        </a>
        <button
          class="btn ghost sm danger-btn"
          type="button"
          :disabled="hasActiveJob"
          @click="emit('deleteProject')"
        >
          <UiIcon name="Trash" /> 删除项目
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.export-pane {
  display: grid;
  gap: 16px;
}
.group-block {
  display: grid;
  gap: 8px;
}
.pane-title {
  font-size: 14px;
}
.export-list,
.job-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 8px;
}
.job-item {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 10px 12px;
  background: var(--subtle);
  display: grid;
  gap: 6px;
}
.job-head,
.job-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.job-msg {
  font-size: 13px;
}
.job-bar-track {
  height: 5px;
  border-radius: 999px;
  background: var(--border);
  overflow: hidden;
}
.job-bar-fill {
  height: 100%;
  background: var(--accent);
  border-radius: 999px;
  transition: width 0.28s ease;
}
.job-badge {
  font-size: 11px;
  font-weight: 500;
  padding: 1px 7px;
  border-radius: 999px;
  background: #fff;
  border: 1px solid var(--border);
}
.job-badge.st-succeeded {
  background: var(--ok-bg);
  color: var(--ok-ink);
  border-color: transparent;
}
.job-badge.st-failed,
.job-badge.st-interrupted {
  background: var(--stale-bg);
  color: var(--stale-ink);
  border-color: transparent;
}
.job-badge.st-running,
.job-badge.st-queued,
.job-badge.st-validating {
  background: var(--accent-subtle);
  color: var(--accent);
  border-color: transparent;
}
.job-log-details summary {
  font-size: 12px;
  cursor: pointer;
}
.job-log {
  margin: 6px 0 0;
  padding: 8px;
  border-radius: 6px;
  background: #18181b;
  color: #e4e4e7;
  font-size: 11px;
  max-height: 160px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}
.export-list li {
  display: grid;
  gap: 4px;
  padding: 8px 0;
  border-bottom: 1px solid var(--border);
}
.export-link {
  min-width: 0;
  display: flex;
  gap: 4px;
  align-items: center;
  color: var(--accent);
  text-decoration: none;
}
.export-link:hover {
  text-decoration: underline;
}
.export-link span:last-child {
  overflow-wrap: anywhere;
}
.export-list time,
.job-meta time {
  font-size: 12px;
}
.export-list time {
  padding-left: 28px;
}
.project-manage {
  padding-top: 8px;
  border-top: 1px solid var(--border);
}
.project-manage a {
  text-decoration: none;
}
.danger-btn {
  color: var(--stale-ink);
}
</style>
