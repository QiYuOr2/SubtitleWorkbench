<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { api, type Export, type Project, type ProjectSummary } from "./api";
import CueEditor from "./CueEditor.vue";
import MediaPane from "./MediaPane.vue";
import SettingsPane from "./SettingsPane.vue";
import UiIcon from "./UiIcon.vue";
import { emptyCue, parseCues, reviews, timecode } from "./subtitles";

const projects = ref<ProjectSummary[]>([]);
const project = ref<Project>();
const exports = ref<Export[]>([]);
const selectedID = ref("");
const selected = computed(() => project.value?.cues.find((cue) => cue.id === selectedID.value));
const orderedCues = computed(() =>
  (project.value?.cues ?? []).slice().sort((a, b) => a.display_start_ms - b.display_start_ms),
);
const view = ref<"project" | "settings">("project");
const panel = ref<"cues" | "style" | "exports">("cues");
const busy = ref(false);
const online = ref(false);
const dirty = ref(false);
const error = ref("");
const notice = ref("");
const currentTime = ref(0);
const newProject = ref<HTMLDialogElement>();
const mediaPane = ref<InstanceType<typeof MediaPane>>();
const upload = ref<HTMLInputElement>();
const name = ref("");
const mediaPath = ref("");
const createError = ref("");

async function run(action: () => Promise<void>, dialog = false) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  createError.value = "";
  notice.value = "";
  try {
    await action();
    online.value = true;
  } catch (failure) {
    const message = failure instanceof Error ? failure.message : String(failure);
    if (dialog) createError.value = message;
    else error.value = message;
  } finally {
    busy.value = false;
  }
}

function applyProject(item: Project, records: Export[]) {
  project.value = item;
  exports.value = records;
  view.value = "project";
  panel.value = "cues";
  currentTime.value = 0;
  dirty.value = false;
  selectedID.value = "";
}

function canSwitch() {
  return !dirty.value || window.confirm("放弃当前项目未保存的修改？");
}

async function load() {
  await run(async () => {
    projects.value = await api.projects();
    const latest = projects.value[0];
    if (latest) applyProject(await api.project(latest.id), await api.exports(latest.id));
  });
}

function selectProject(id: string) {
  if (project.value?.id === id) {
    view.value = "project";
    return;
  }
  if (!canSwitch()) return;
  void run(async () => {
    applyProject(await api.project(id), await api.exports(id));
  });
}

function showNew() {
  createError.value = "";
  name.value = "";
  mediaPath.value = "";
  newProject.value?.showModal();
}

function createProject() {
  if (!canSwitch()) return;
  void run(async () => {
    const item = await api.create(name.value, mediaPath.value);
    projects.value.unshift({ id: item.id, name: item.name, revision: item.revision });
    applyProject(item, []);
    newProject.value?.close();
  }, true);
}

function selectCue(id: string) {
  selectedID.value = id;
  const cue = project.value?.cues.find((item) => item.id === id);
  if (cue) mediaPane.value?.seek(cue.display_start_ms);
}

function addCue() {
  if (!project.value) return;
  const duration = project.value.media.duration_ms;
  const start = Math.min(currentTime.value, Math.max(0, duration - 10));
  const cue = emptyCue(start, Math.min(start + 2000, duration));
  project.value.cues.push(cue);
  selectCue(cue.id);
  dirty.value = true;
}

function removeCue() {
  if (!project.value) return;
  project.value.cues = project.value.cues.filter((cue) => cue.id !== selectedID.value);
  selectedID.value = "";
  dirty.value = true;
}

async function importCues(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || !project.value) return;
  const activeID = project.value.id;
  await run(async () => {
    if (file.size > 8 * 1024 * 1024) throw new Error("字幕文件须小于 8 MB");
    const cues = parseCues(await file.text());
    if (project.value?.id !== activeID) return;
    if (project.value.cues.length + cues.length > 10000)
      throw new Error("项目最多保存 10,000 条字幕");
    const ids = new Set(project.value.cues.map((cue) => cue.id));
    for (const cue of cues) {
      if (!cue.id.trim() || ids.has(cue.id)) throw new Error("字幕 ID 为空或与其他字幕重复");
      ids.add(cue.id);
    }
    project.value.cues.push(...cues);
    selectCue(cues[0].id);
    dirty.value = true;
    notice.value = `已导入 ${cues.length} 条字幕，请保存`;
  });
}

async function save() {
  if (!project.value || !dirty.value) return;
  project.value = await api.save(project.value);
  dirty.value = false;
}

function exportASS() {
  void run(async () => {
    await save();
    if (!project.value) return;
    const record = await api.export(project.value);
    exports.value.unshift(record);
    panel.value = "exports";
    notice.value = "ASS 已生成";
  });
}

function warnBeforeClose(event: BeforeUnloadEvent) {
  if (dirty.value) event.preventDefault();
}

onMounted(() => {
  window.addEventListener("beforeunload", warnBeforeClose);
  void load();
});
onBeforeUnmount(() => window.removeEventListener("beforeunload", warnBeforeClose));
</script>

<template>
  <div class="app-layout">
    <aside class="sidebar" aria-label="导航">
      <div class="brand">
        <span class="brand-icon"><UiIcon name="Subtitles" /></span><span>字幕工作台</span>
      </div>
      <div class="sidebar-content">
        <div class="sidebar-heading">
          <span>项目</span>
          <button
            class="btn ghost icon-button"
            type="button"
            aria-label="新建项目"
            title="新建项目"
            :disabled="busy"
            @click="showNew"
          >
            <UiIcon name="Plus" />
          </button>
        </div>
        <ul v-if="projects.length" class="project-list">
          <li v-for="item in projects" :key="item.id">
            <button
              class="nav-item"
              type="button"
              :disabled="busy"
              :aria-current="project?.id === item.id && view === 'project' ? 'page' : undefined"
              @click="selectProject(item.id)"
            >
              <UiIcon name="Folder" /><span>{{ item.name }}</span>
            </button>
          </li>
        </ul>
      </div>
      <button
        class="nav-item nav-settings"
        type="button"
        :disabled="busy"
        :aria-current="view === 'settings' ? 'page' : undefined"
        @click="
          view = 'settings';
          currentTime = 0;
        "
      >
        <UiIcon name="Settings" /><span>设置</span>
      </button>
    </aside>

    <main v-if="view === 'settings'" class="main-content"><SettingsPane /></main>
    <main v-else class="main-content">
      <header class="page-header">
        <div class="page-title">
          <h1>{{ project?.name ?? "本地项目" }}</h1>
        </div>
        <div v-if="project" class="actions">
          <span class="save-status muted" role="status">{{
            dirty ? "有未保存修改" : `已保存 · 修订 ${project.revision}`
          }}</span>
          <button class="btn outline" type="button" :disabled="!dirty || busy" @click="run(save)">
            保存
          </button>
          <button
            class="btn primary"
            type="button"
            :disabled="!project.cues.length || busy"
            @click="exportASS"
          >
            <UiIcon name="Download" /> 导出 ASS
          </button>
        </div>
      </header>
      <p v-if="error" class="message" role="alert">
        <UiIcon name="CircleAlert" />{{ error }}
        <button v-if="!online" class="btn outline" type="button" @click="load">重试连接</button>
      </p>
      <p v-if="notice" class="message notice" role="status">{{ notice }}</p>

      <div v-if="project" class="workspace" :aria-busy="busy">
        <MediaPane
          ref="mediaPane"
          :key="project.id"
          :project="project"
          :selectedID="selectedID"
          @select="selectCue"
          @time="currentTime = $event"
        />
        <fieldset class="workspace-controls" :disabled="busy">
          <legend class="sr-only">字幕工作区</legend>
          <div class="panel-navigation" role="group" aria-label="工作区面板">
            <button
              class="btn ghost"
              type="button"
              :aria-pressed="panel === 'cues'"
              @click="panel = 'cues'"
            >
              字幕
            </button>
            <button
              class="btn ghost"
              type="button"
              :aria-pressed="panel === 'style'"
              @click="panel = 'style'"
            >
              样式
            </button>
            <button
              class="btn ghost"
              type="button"
              :aria-pressed="panel === 'exports'"
              @click="panel = 'exports'"
            >
              导出记录
            </button>
          </div>
          <template v-if="panel === 'cues'">
            <section aria-labelledby="subtitles-heading">
              <div class="section-heading list-heading">
                <h2 id="subtitles-heading">
                  双语字幕 <span class="count muted">{{ project.cues.length }}</span>
                </h2>
                <div class="actions">
                  <input
                    ref="upload"
                    type="file"
                    hidden
                    accept=".json,application/json"
                    @change="importCues"
                  />
                  <button class="btn ghost" type="button" @click="upload?.click()">
                    <UiIcon name="Upload" /> 导入 JSON
                  </button>
                  <button class="btn outline" type="button" @click="addCue">
                    <UiIcon name="Plus" /> 添加
                  </button>
                </div>
              </div>
              <div v-if="orderedCues.length" class="cue-list-scroll">
                <table class="cue-list">
                  <thead>
                    <tr>
                      <th scope="col">显示起点</th>
                      <th scope="col">译文 / 原文</th>
                      <th scope="col">译文审核</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr
                      v-for="cue in orderedCues"
                      :key="cue.id"
                      :class="{ 'is-selected': cue.id === selectedID }"
                      @click="selectCue(cue.id)"
                    >
                      <td>
                        <button
                          class="cue-time mono"
                          type="button"
                          :aria-pressed="cue.id === selectedID"
                          @click.stop="selectCue(cue.id)"
                        >
                          {{ timecode(cue.display_start_ms) }}
                        </button>
                      </td>
                      <td>
                        <span class="cue-line">{{
                          cue.target_text || cue.source_text || "空白字幕"
                        }}</span
                        ><span v-if="cue.target_text && cue.source_text" class="cue-line muted">{{
                          cue.source_text
                        }}</span>
                      </td>
                      <td class="muted">{{ reviews[cue.review.translation] }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div v-else class="cue-empty muted">添加字幕，或导入已有的 JSON。</div>
            </section>
            <CueEditor
              v-if="selected"
              :key="selected.id"
              :cue="selected"
              @edit="dirty = true"
              @remove="removeCue"
            />
          </template>
          <section v-else-if="panel === 'style'" class="style-pane" aria-labelledby="style-heading">
            <h2 id="style-heading">字幕样式</h2>
            <div class="field-grid">
              <label
                >译文字号（px）
                <input
                  v-model.number="project.style.target_size"
                  type="number"
                  min="16"
                  max="200"
                  @change="dirty = true"
              /></label>
              <label
                >原文字号（px）
                <input
                  v-model.number="project.style.source_size"
                  type="number"
                  min="12"
                  max="200"
                  @change="dirty = true"
              /></label>
            </div>
            <label
              >底部锚点（从画面顶部计） <output>{{ project.style.bottom_anchor }}%</output>
              <input
                v-model.number="project.style.bottom_anchor"
                type="range"
                min="50"
                max="99"
                @input="dirty = true"
              />
            </label>
          </section>
          <section v-else class="export-pane" aria-labelledby="exports-heading">
            <h2 id="exports-heading">导出记录</h2>
            <p v-if="!exports.length" class="muted">暂无导出记录</p>
            <ul v-else class="export-list">
              <li v-for="record in exports" :key="record.id">
                <a class="export-link" :href="`/api/exports/${record.id}`" download
                  ><UiIcon name="Download" /><span>{{ record.name }}</span></a
                >
                <time class="muted mono" :datetime="record.created_at">{{
                  new Date(record.created_at).toLocaleString()
                }}</time>
              </li>
            </ul>
          </section>
        </fieldset>
      </div>

      <section v-else-if="online" class="empty-projects" aria-labelledby="empty-heading">
        <span class="empty-icon"><UiIcon name="Film" /></span>
        <h2 id="empty-heading">还没有项目</h2>
        <button class="btn primary" type="button" :disabled="busy" @click="showNew">
          <UiIcon name="Plus" /> 新建项目
        </button>
      </section>
      <p v-else-if="busy" class="muted" role="status">正在连接本地服务…</p>
    </main>

    <dialog ref="newProject" aria-labelledby="new-title" @cancel="busy && $event.preventDefault()">
      <form class="dialog-form" @submit.prevent="createProject">
        <div class="section-heading">
          <h2 id="new-title">新建项目</h2>
          <button
            class="btn ghost icon-button"
            type="button"
            :disabled="busy"
            aria-label="关闭"
            @click="newProject?.close()"
          >
            <UiIcon name="X" />
          </button>
        </div>
        <label
          >项目名称
          <input
            v-model="name"
            :disabled="busy"
            placeholder="默认使用媒体文件名"
            maxlength="80"
            autofocus
        /></label>
        <label
          >本机媒体路径
          <input
            v-model="mediaPath"
            :disabled="busy"
            placeholder="例如 D:\Videos\clip.mp4"
            required
        /></label>
        <p v-if="createError" class="message" role="alert">
          <UiIcon name="CircleAlert" />{{ createError }}
        </p>
        <div class="actions dialog-actions">
          <button class="btn outline" type="button" :disabled="busy" @click="newProject?.close()">
            取消
          </button>
          <button class="btn primary" type="submit" :disabled="busy">
            {{ busy ? "正在检测…" : "创建项目" }}
          </button>
        </div>
      </form>
    </dialog>
  </div>
</template>
