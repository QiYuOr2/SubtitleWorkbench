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
  if (
    (event.code === "Space" || event.key === " ") &&
    !event.ctrlKey &&
    !event.altKey &&
    !event.metaKey &&
    !event.repeat
  ) {
    const el = document.activeElement as HTMLElement | null;
    const tag = el?.tagName;
    const inForm =
      tag === "INPUT" ||
      tag === "TEXTAREA" ||
      tag === "SELECT" ||
      !!el?.isContentEditable ||
      !!el?.closest("dialog[open]");
    if (!inForm) {
      event.preventDefault();
      void mediaPane.value?.togglePlayback();
      return;
    }
  }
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
  <div class="min-h-screen lg:h-screen flex flex-col">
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

    <div
      v-if="wb.activeJob.value"
      class="flex flex-col items-stretch gap-1.5 px-4 py-2 bg-accent-subtle text-accent border-b border-line text-13px"
      role="status"
    >
      <div class="flex items-center gap-2">
        <UiIcon name="AudioLines" />
        <span class="flex-1 min-w-0 break-words">{{ wb.activeJob.value.message }}</span>
        <span v-if="wb.activeJob.value.progress > 0" class="tabular-nums text-12px font-semibold">
          {{ wb.activeJob.value.progress }}%
        </span>
        <button
          class="btn btn-outline btn-sm"
          type="button"
          :disabled="wb.activeJob.value.status === 'cancelling'"
          @click="wb.cancelActiveJob"
        >
          取消
        </button>
      </div>
      <div class="h-1.25 rounded-full bg-accent/16 overflow-hidden" aria-hidden="true">
        <div
          class="h-full rounded-full bg-accent transition-[width] duration-280 ease-out"
          :class="{ 'w-32% animate-[job-slide_1.2s_ease-in-out_infinite]': wb.activeJob.value.progress <= 0 }"
          :style="wb.activeJob.value.progress > 0 ? { width: `${wb.activeJob.value.progress}%` } : undefined"
        />
      </div>
    </div>

    <p
      v-if="wb.error.value"
      class="flex items-center gap-2 px-4 py-2 bg-subtle border-b border-line text-13px"
      role="alert"
    >
      <UiIcon name="CircleAlert" />{{ wb.error.value }}
      <button v-if="!wb.online.value" class="btn btn-outline btn-sm" type="button" @click="wb.load">
        重试连接
      </button>
    </p>
    <p
      v-if="wb.notice.value"
      class="flex items-center gap-2 px-4 py-2 bg-accent-subtle text-accent border-b border-line text-13px"
      role="status"
    >
      {{ wb.notice.value }}
    </p>

    <main v-if="wb.view.value === 'settings'" class="flex-1 overflow-y-auto px-8 py-6">
      <SettingsPane @close="toggleSettings" />
    </main>

    <template v-else-if="wb.project.value">
      <main
        class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_410px] xl:grid-cols-[minmax(0,1fr)_440px]"
        :aria-busy="wb.busy.value"
      >
        <MediaPane
          ref="mediaPane"
          :key="`${wb.project.value.id}-${wb.mediaReloadKey.value}`"
          :project="wb.project.value"
          :selectedID="wb.selectedID.value"
          :media-reload-key="wb.mediaReloadKey.value"
          :has-active-job="!!wb.activeJob.value"
        :recent-cue-ids="wb.recentCueIds.value"
          @time="handleTimeUpdate"
          @update-anchor="wb.updateStyle({ bottom_anchor: $event }, false)"
          @generate-proxy="wb.startProxy"
        />

        <fieldset
          class="p-0 border-0 m-0 flex flex-col min-w-0 min-h-0 bg-white"
          :disabled="wb.busy.value"
        >
          <legend class="sr-only">字幕工作区</legend>
          <div class="px-4 py-2.5 border-b border-line shrink-0">
            <div class="seg-tabs" role="group" aria-label="工作区面板">
              <button
                class="seg-tab"
                type="button"
                :aria-pressed="wb.panel.value === 'cues'"
                @click="wb.panel.value = 'cues'"
              >
                字幕 <span class="tabular-nums">{{ wb.project.value.cues.length }}</span>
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

          <div class="flex-1 min-h-0 overflow-y-auto px-4 pt-3 pb-4 flex flex-col gap-3">
            <template v-if="wb.panel.value === 'cues'">
              <CueList
                :cues="wb.orderedCues.value"
                :speakers="wb.project.value.speakers"
                :selected-i-d="wb.selectedID.value"
                :strip-trailing-period="wb.project.value.style.strip_trailing_period"
                :has-active-job="!!wb.activeJob.value"
                :recent-cue-ids="wb.recentCueIds.value"
                @select="selectCue"
                @add="addCue"
                @import-file="wb.importCuesFromFile"
                @toggle-strip-period="wb.updateStyle({ strip_trailing_period: $event })"
                @delete-cue="wb.removeCueById"
                @retranscribe-cue="(cue) => wb.startTranscribeRange(cue.display_start_ms, cue.display_end_ms, cue.id)"
              />
              <CueEditor
                v-if="wb.selected.value"
                :key="wb.selected.value.id"
                :project-id="wb.project.value.id"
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
        :has-active-job="!!wb.activeJob.value"
        @select="selectCue"
        @seek="mediaPane?.seek($event)"
        @set-timing-mode="wb.setTimingMode"
        @update-cue-timing="(id, patch, track) => { wb.selectedID.value = id; wb.updateCue(id, patch, track); }"
        @shift-all="wb.shiftUnlockedCues"
        @create-range="(s, e) => { mediaPane?.seek(s); void wb.startTranscribeRange(s, e); }"
        @create-blank-range="(s, e) => { mediaPane?.seek(s); wb.addBlankCueInRange(s, e); }"
        @delete-cue="wb.removeCueById"
        @retranscribe-cue="(cue) => wb.startTranscribeRange(cue.display_start_ms, cue.display_end_ms, cue.id)"
        @split="wb.splitSelectedCue"
        @merge="wb.mergeWithNextCue"
      />
    </template>

    <main v-else class="flex-1 overflow-y-auto px-8 py-6">
      <section
        v-if="wb.online.value"
        class="min-h-90 flex flex-col items-center justify-center gap-2 bg-[#fafafa] rounded-xl border border-dashed border-field p-6 text-center"
        aria-labelledby="empty-heading"
      >
        <span class="size-12 grid place-items-center rounded-lg bg-white border border-line mb-1 text-muted">
          <UiIcon name="Film" />
        </span>
        <h2 id="empty-heading" class="text-18px font-semibold">还没有项目</h2>
        <button class="btn btn-primary" type="button" :disabled="wb.busy.value" @click="openNewProject">
          <UiIcon name="Plus" /> 新建项目
        </button>
      </section>
      <p v-else-if="wb.busy.value" class="text-muted" role="status">正在连接本地服务…</p>
    </main>

    <NewProjectDialog
      ref="newDialog"
      :busy="wb.busy.value"
      :error="wb.createError.value"
      @create="handleCreateProject"
    />
  </div>
</template>
