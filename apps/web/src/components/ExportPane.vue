<script setup lang="ts">
import type { Export } from "../api";
import UiIcon from "../UiIcon.vue";

defineProps<{ exports: Export[] }>();
</script>

<template>
  <section class="export-pane" aria-labelledby="exports-heading">
    <h2 id="exports-heading" class="pane-title">导出记录</h2>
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
  </section>
</template>

<style scoped>
.export-pane {
  display: grid;
  gap: 12px;
}
.pane-title {
  font-size: 14px;
}
.export-list {
  list-style: none;
  margin: 0;
  padding: 0;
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
.export-list time {
  padding-left: 28px;
  font-size: 12px;
}
</style>
