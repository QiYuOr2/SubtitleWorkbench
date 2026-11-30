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

function jobBadgeClass(status: string) {
  if (status === "succeeded") return "bg-ok-bg text-ok-ink border-transparent";
  if (status === "failed" || status === "interrupted") return "bg-stale-bg text-stale-ink border-transparent";
  if (status === "running" || status === "queued" || status === "validating") {
    return "bg-accent-subtle text-accent border-transparent";
  }
  return "bg-white text-muted border-line";
}
</script>

<template>
  <section class="grid gap-4" aria-labelledby="exports-heading">
    <div class="grid gap-2">
      <div class="section-head">
        <h2 class="text-14px font-semibold">后台任务与压制</h2>
        <button
          class="btn btn-primary btn-sm"
          type="button"
          :disabled="!hasVideo || !hasCues || hasActiveJob"
          @click="emit('burnVideo')"
        >
          压制成品视频
        </button>
      </div>
      <p v-if="!jobs.length" class="text-13px text-muted">暂无识别或处理任务</p>
      <ul v-else class="list-none m-0 p-0 grid gap-2">
        <li
          v-for="item in jobs"
          :key="item.id"
          class="border border-line rounded-lg px-3 py-2.5 bg-subtle grid gap-1.5"
        >
          <div class="section-head">
            <strong class="text-13px font-semibold">
              {{
                item.kind === "transcribe"
                  ? "提取并识别"
                  : item.kind === "transcribe_range"
                    ? "区间识别"
                  : item.kind === "translate"
                    ? "自动翻译"
                    : item.kind === "burn"
                      ? "压制成品视频"
                      : item.kind === "proxy"
                        ? "生成审片代理"
                        : item.kind
              }}
            </strong>
            <span class="badge-pill border" :class="jobBadgeClass(item.status)">
              {{ statusText[item.status] || item.status }}
            </span>
          </div>
          <p class="text-13px text-ink break-words">{{ item.message }}</p>
          <div
            v-if="item.status === 'queued' || item.status === 'running' || item.status === 'validating'"
            class="h-1.25 rounded-full bg-line overflow-hidden"
          >
            <div
              class="h-full bg-accent rounded-full transition-[width] duration-280 ease-out"
              :style="{ width: `${Math.max(6, item.progress || 0)}%` }"
            />
          </div>
          <div class="section-head">
            <time class="text-12px text-muted tabular-nums" :datetime="item.updated_at">
              {{ new Date(item.updated_at).toLocaleString() }}
            </time>
            <button
              v-if="item.status === 'queued' || item.status === 'running'"
              class="btn btn-outline btn-sm"
              type="button"
              @click="emit('cancelJob')"
            >
              取消任务
            </button>
          </div>
          <details v-if="item.log">
            <summary class="text-12px text-muted cursor-pointer">查看运行日志</summary>
            <pre class="mt-1.5 p-2 rounded-6px bg-[#18181b] text-[#e4e4e7] text-11px tabular-nums max-h-40 overflow-auto whitespace-pre-wrap break-all">{{ item.log }}</pre>
          </details>
        </li>
      </ul>
    </div>

    <div class="grid gap-2">
      <h2 id="exports-heading" class="text-14px font-semibold">ASS 导出记录</h2>
      <p v-if="!exports.length" class="text-13px text-muted">暂无导出记录</p>
      <ul v-else class="list-none m-0 p-0 grid divide-y divide-line">
        <li v-for="record in exports" :key="record.id" class="grid gap-1 py-2">
          <a
            class="min-w-0 flex items-center gap-1 text-accent no-underline hover:underline"
            :href="`/api/exports/${record.id}`"
            download
          >
            <UiIcon name="Download" />
            <span class="break-words">{{ record.name }}</span>
          </a>
          <time class="text-12px text-muted tabular-nums pl-6" :datetime="record.created_at">
            修订 r{{ record.revision }} · {{ new Date(record.created_at).toLocaleString() }}
          </time>
        </li>
      </ul>
    </div>

    <div class="grid gap-2 pt-3 border-t border-line">
      <h2 class="text-14px font-semibold">项目归档与管理</h2>
      <div class="actions-row">
        <a class="btn btn-outline btn-sm no-underline" :href="`/api/projects/${projectId}/bundle`" download>
          <UiIcon name="Download" /> 导出项目包 (JSON)
        </a>
        <button
          class="btn btn-ghost btn-sm text-stale-ink"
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
