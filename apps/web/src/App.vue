<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import CueEditor from "./components/CueEditor.vue";
import CueList from "./components/CueList.vue";
import ExportPane from "./components/ExportPane.vue";
import NewProjectDialog from "./components/NewProjectDialog.vue";
import ProjectHeader from "./components/ProjectHeader.vue";
import SpeakersPane from "./components/SpeakersPane.vue";
import StylePane from "./components/StylePane.vue";
import TimelineDock from "./components/TimelineDock.vue";
import { useWorkbench } from "./composables/useWorkbench";
import { eventToShortcut, loadShortcuts, type ShortcutConfig } from "./shortcuts";
import MediaPane from "./MediaPane.vue";
import SettingsPane from "./SettingsPane.vue";
import UiIcon from "./UiIcon.vue";

const wb = useWorkbench();
const mediaPane = ref<InstanceType<typeof MediaPane>>();
const newDialog = ref<InstanceType<typeof NewProjectDialog>>();
const shortcuts = ref<ShortcutConfig>(loadShortcuts());

const selectedIndex = computed(() =>
  wb.orderedCues.value.findIndex((item) => item.id === wb.selectedID.value),
);
const hasPrevCue = computed(() => selectedIndex.value > 0);
const hasNextCue = computed(
  () => selectedIndex.value >= 0 && selectedIndex.value < wb.orderedCues.value.length - 1,
);

function stepCue(delta: number) {
  const list = wb.orderedCues.value;
  if (!list.length) return;
  const idx = selectedIndex.value;
  const nextIdx = idx < 0 ? 0 : idx + delta;
  if (nextIdx < 0 || nextIdx >= list.length) return;
  selectCue(list[nextIdx].id);
}

function handleKeydown(event: KeyboardEvent) {
  if (wb.view.value !== "project" || !wb.project.value) return;
  const combo = eventToShortcut(event);
  if (!combo) return;
  if (combo === shortcuts.value.nextCue) {
    event.preventDefault();
    stepCue(1);
  } else if (combo === shortcuts.value.prevCue) {
    event.preventDefault();
    stepCue(-1);
  }
}

function selectCue(id: string) {
  wb.selectedID.value = id;
  const cue = wb.project.value?.cues.find((item) => item.id === id);
  if (cue) mediaPane.value?.seek(cue.display_start_ms);
}

function handleTimeUpdate(ms: number) {
  wb.currentTime.value = ms;
  const active = wb.orderedCues.value.find(
    (cue) => cue.display_start_ms <= ms && ms < cue.display_end_ms,
  );
  if (!active || active.id === wb.selectedID.value) return;
  const tag = document.activeElement?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  wb.selectedID.value = active.id;
}

function addCue() {
  const cue = wb.addCue();
  if (cue) mediaPane.value?.seek(cue.display_start_ms);
}

function openNewProject() {
  wb.createError.value = "";
  newDialog.value?.open();
}

async function handleCreateProject(name: string, mediaPath: string) {
  const created = await wb.createProject(name, mediaPath);
  if (created) newDialog.value?.close();
}

function toggleSettings() {
  wb.view.value = wb.view.value === "settings" ? "project" : "settings";
  if (wb.view.value === "settings") wb.currentTime.value = 0;
  else shortcuts.value = loadShortcuts();
}

function warnBeforeClose(event: BeforeUnloadEvent) {
  if (wb.dirty.value) event.preventDefault();
}

onMounted(() => {
  window.addEventListener("beforeunload", warnBeforeClose);
  window.addEventListener("keydown", handleKeydown);
  void wb.load();
});
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", warnBeforeClose);
  window.removeEventListener("keydown", handleKeydown);
});
</script>

<template>
  <div class="app-shell">
    <ProjectHeader
      :projects="wb.projects.value"
      :project="wb.project.value"
      :view="wb.view.value"
      :busy="wb.busy.value"
      :dirty="wb.dirty.value"
      :has-active-job="!!wb.activeJob.value"
      :can-undo="wb.canUndo.value"
      :can-redo="wb.canRedo.value"
      @select-project="wb.selectProject"
      @open-new="openNewProject"
      @open-settings="toggleSettings"
      @transcribe="wb.startTranscribe"
      @translate="wb.startTranslate"
      @undo="wb.undo"
      @redo="wb.redo"
      @save="wb.run(wb.save)"
      @export-ass="wb.exportASS"
    />

    <div v-if="wb.activeJob.value" class="banner job-banner" role="status">
      <div class="job-banner-row">
        <UiIcon name="AudioLines" />
        <span class="job-banner-msg">{{ wb.activeJob.value.message }}</span>
        <span v-if="wb.activeJob.value.progress > 0" class="mono job-pct">
          {{ wb.activeJob.value.progress }}%
        </span>
        <button
          class="btn outline sm"
          type="button"
          :disabled="wb.activeJob.value.status === 'cancelling'"
          @click="wb.cancelActiveJob"
        >
          取消
        </button>
      </div>
      <div class="job-progress-track" aria-hidden="true">
        <div
          class="job-progress-fill"
          :class="{ 'is-indeterminate': wb.activeJob.value.progress <= 0 }"
          :style="wb.activeJob.value.progress > 0 ? { width: `${wb.activeJob.value.progress}%` } : undefined"
        />
      </div>
    </div>

    <p v-if="wb.error.value" class="banner" role="alert">
      <UiIcon name="CircleAlert" />{{ wb.error.value }}
      <button v-if="!wb.online.value" class="btn outline sm" type="button" @click="wb.load">
        重试连接
      </button>
    </p>
    <p v-if="wb.notice.value" class="banner notice" role="status">{{ wb.notice.value }}</p>

    <main v-if="wb.view.value === 'settings'" class="settings-shell">
      <SettingsPane @close="toggleSettings" />
    </main>

    <template v-else-if="wb.project.value">
      <main class="workspace-upper" :aria-busy="wb.busy.value">
        <MediaPane
          ref="mediaPane"
          :key="`${wb.project.value.id}-${wb.mediaReloadKey.value}`"
          :project="wb.project.value"
          :selectedID="wb.selectedID.value"
          :media-reload-key="wb.mediaReloadKey.value"
          :has-active-job="!!wb.activeJob.value"
          @time="handleTimeUpdate"
          @update-anchor="wb.updateStyle({ bottom_anchor: $event }, false)"
          @generate-proxy="wb.startProxy"
        />

        <fieldset class="right-pane" :disabled="wb.busy.value">
          <legend class="sr-only">字幕工作区</legend>
          <div class="right-tabs-bar">
            <div class="seg-tabs" role="group" aria-label="工作区面板">
              <button
                class="seg-tab"
                type="button"
                :aria-pressed="wb.panel.value === 'cues'"
                @click="wb.panel.value = 'cues'"
              >
                字幕 <span class="mono">{{ wb.project.value.cues.length }}</span>
              </button>
              <button
                class="seg-tab"
                type="button"
                :aria-pressed="wb.panel.value === 'style'"
                @click="wb.panel.value = 'style'"
              >
                样式
              </button>
              <button
                class="seg-tab"
                type="button"
                :aria-pressed="wb.panel.value === 'speakers'"
                @click="wb.panel.value = 'speakers'"
              >
                角色
              </button>
              <button
                class="seg-tab"
                type="button"
                :aria-pressed="wb.panel.value === 'exports'"
                @click="wb.panel.value = 'exports'"
              >
                导出与任务
              </button>
            </div>
          </div>

          <div class="right-body">
            <template v-if="wb.panel.value === 'cues'">
              <CueList
                :cues="wb.orderedCues.value"
                :speakers="wb.project.value.speakers"
                :selected-i-d="wb.selectedID.value"
                :strip-trailing-period="wb.project.value.style.strip_trailing_period"
                @select="selectCue"
                @add="addCue"
                @import-file="wb.importCuesFromFile"
              />
              <CueEditor
                v-if="wb.selected.value"
                :key="wb.selected.value.id"
                :cue="wb.selected.value"
                :speakers="wb.project.value.speakers"
                :has-prev="hasPrevCue"
                :has-next="hasNextCue"
                :prev-shortcut="shortcuts.prevCue"
                :next-shortcut="shortcuts.nextCue"
                @update="wb.updateCue(wb.selected.value.id, $event)"
                @remove="wb.removeSelectedCue"
                @prev="stepCue(-1)"
                @next="stepCue(1)"
              />
            </template>

            <StylePane
              v-else-if="wb.panel.value === 'style'"
              :global-style="wb.project.value.style"
              :speakers="wb.project.value.speakers"
              :selected-cue="wb.selected.value"
              @update-global="(patch, track) => wb.updateStyle(patch, track)"
              @update-speaker-style="(id, ov, track) => wb.updateSpeaker(id, { style_override: ov }, track)"
              @update-cue-style="(id, ov, track) => wb.updateCue(id, { style_override: ov }, track)"
            />

            <SpeakersPane
              v-else-if="wb.panel.value === 'speakers'"
              :speakers="wb.project.value.speakers"
              :style="wb.project.value.style"
              @add-speaker="wb.addSpeaker"
              @update-speaker="(id, patch, track) => wb.updateSpeaker(id, patch, track)"
              @remove-speaker="wb.removeSpeaker"
              @update-style="(patch) => wb.updateStyle(patch)"
            />

            <ExportPane
              v-else
              :project-id="wb.project.value.id"
              :exports="wb.exports.value"
              :jobs="wb.jobs.value"
              :has-video="!!wb.project.value.media.video_codec"
              :has-cues="wb.project.value.cues.length > 0"
              :has-active-job="!!wb.activeJob.value"
              @cancel-job="wb.cancelActiveJob"
              @burn-video="wb.startBurn"
              @delete-project="wb.deleteCurrentProject"
            />
          </div>
        </fieldset>
      </main>

      <TimelineDock
        :project-id="wb.project.value.id"
        :cues="wb.orderedCues.value"
        :duration="wb.project.value.media.duration_ms"
        :current-time="wb.currentTime.value"
        :selected-i-d="wb.selectedID.value"
        :timing-mode="wb.timingMode.value"
        @select="selectCue"
        @seek="mediaPane?.seek($event)"
        @set-timing-mode="wb.setTimingMode"
        @update-cue-timing="(id, patch, track) => { wb.selectedID.value = id; wb.updateCue(id, patch, track); }"
        @shift-all="wb.shiftUnlockedCues"
        @split="wb.splitSelectedCue"
        @merge="wb.mergeWithNextCue"
      />
    </template>

    <main v-else class="empty-shell">
      <section v-if="wb.online.value" class="empty-projects" aria-labelledby="empty-heading">
        <span class="empty-icon"><UiIcon name="Film" /></span>
        <h2 id="empty-heading">还没有项目</h2>
        <button class="btn primary" type="button" :disabled="wb.busy.value" @click="openNewProject">
          <UiIcon name="Plus" /> 新建项目
        </button>
      </section>
      <p v-else-if="wb.busy.value" class="muted" role="status">正在连接本地服务…</p>
    </main>

    <NewProjectDialog
      ref="newDialog"
      :busy="wb.busy.value"
      :error="wb.createError.value"
      @create="handleCreateProject"
    />
  </div>
</template>

<style scoped>
.app-shell {
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  background: var(--subtle);
  border-bottom: 1px solid var(--border);
  font-size: 13px;
}
.banner.notice,
.banner.job-banner {
  background: var(--accent-subtle);
  color: var(--accent);
}
.banner.job-banner {
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
}
.job-banner-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.job-banner-msg {
  flex: 1;
  min-width: 0;
}
.job-pct {
  font-size: 12px;
  font-weight: 600;
}
.job-progress-track {
  height: 5px;
  border-radius: 999px;
  background: rgb(76 80 161 / 0.16);
  overflow: hidden;
}
.job-progress-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
  transition: width 0.28s ease;
}
.job-progress-fill.is-indeterminate {
  width: 32%;
  animation: job-slide 1.2s ease-in-out infinite;
}
@keyframes job-slide {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(350%); }
}
.workspace-upper {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1.12fr) minmax(420px, 1fr);
}
.right-pane {
  padding: 0;
  border: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: #fff;
}
.right-tabs-bar {
  padding: 10px 16px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}
.right-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 16px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.settings-shell,
.empty-shell {
  flex: 1;
  overflow-y: auto;
  padding: 24px 32px;
}
@media (max-width: 960px) {
  .app-shell {
    height: auto;
    min-height: 100vh;
  }
  .workspace-upper {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
