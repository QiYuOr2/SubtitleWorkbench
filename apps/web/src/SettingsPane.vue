<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { api, type Settings, type ToolStatus } from "./api";
import InfoTip from "./components/InfoTip.vue";
import {
  DEFAULT_SHORTCUTS,
  eventToShortcut,
  formatShortcutLabel,
  loadShortcuts,
  saveShortcuts,
  type ShortcutConfig,
} from "./shortcuts";
import UiIcon from "./UiIcon.vue";

const emit = defineEmits<{ close: [] }>();

type SettingsTab = "tools" | "asr" | "translate" | "shortcuts";

const tabs: { id: SettingsTab; label: string; desc: string }[] = [
  { id: "tools", label: "工具与输出", desc: "配置本机 FFmpeg / ffprobe 及成品视频输出位置" },
  { id: "asr", label: "语音识别", desc: "配置本地 Whisper 识别引擎、模型目录与推理参数" },
  { id: "translate", label: "自动翻译", desc: "配置 OpenAI 兼容的本地模型或远程翻译服务与术语表" },
  { id: "shortcuts", label: "快捷键", desc: "自定义字幕校对时的键盘导航组合键（自动生效）" },
];

const activeTab = ref<SettingsTab>("tools");
const settings = ref<Settings>();
const tools = ref<ToolStatus[]>([]);
const busy = ref(false);
const picking = ref("");
const error = ref("");
const feedback = ref("");
const showApiKey = ref(false);
const shortcuts = ref<ShortcutConfig>(loadShortcuts());
const recording = ref<"" | "prevCue" | "nextCue">("");

const currentTabMeta = computed(() => tabs.find((t) => t.id === activeTab.value) ?? tabs[0]);

const visibleTools = computed(() => {
  if (activeTab.value === "tools") {
    return tools.value.filter((t) => t.name === "ffmpeg" || t.name === "ffprobe");
  }
  if (activeTab.value === "asr") {
    return tools.value.filter((t) => t.name !== "ffmpeg" && t.name !== "ffprobe");
  }
  return tools.value;
});

onMounted(async () => {
  try {
    settings.value = await api.settings();
  } catch (failure) {
    error.value = String((failure as Error).message);
  }
});

async function browsePath(
  field: "ffmpeg" | "ffprobe" | "asr_xxl_path" | "asr_python" | "asr_model_dir" | "export_dir",
  kind: "file" | "folder",
  preset?: "media" | "exe",
) {
  if (!settings.value || busy.value || picking.value) return;
  picking.value = field;
  error.value = "";
  try {
    const result = await api.pickPath(kind, preset);
    if (result.path) {
      settings.value[field] = result.path;
      tools.value = [];
      feedback.value = "";
    }
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : String(failure);
  } finally {
    picking.value = "";
  }
}

function resetCheck() {
  tools.value = [];
  feedback.value = "";
}

function handleDeviceChange() {
  if (!settings.value) return;
  if (settings.value.asr_device === "cuda") {
    settings.value.asr_compute_type = "float16";
  } else if (settings.value.asr_device === "cpu") {
    settings.value.asr_compute_type = "int8";
  }
  resetCheck();
}

function recordShortcut(field: "prevCue" | "nextCue", event: KeyboardEvent) {
  event.preventDefault();
  const combo = eventToShortcut(event);
  if (!combo) return;
  shortcuts.value = { ...shortcuts.value, [field]: combo };
  saveShortcuts(shortcuts.value);
  recording.value = "";
  feedback.value = "快捷键已保存";
}

function resetShortcuts() {
  shortcuts.value = { ...DEFAULT_SHORTCUTS };
  saveShortcuts(shortcuts.value);
  feedback.value = "已恢复默认快捷键";
}

async function submit(action: "save" | "check") {
  if (!settings.value) return;
  busy.value = true;
  error.value = "";
  feedback.value = "";
  try {
    if (action === "save") {
      settings.value = await api.saveSettings(settings.value);
      feedback.value = "设置已保存";
    } else {
      tools.value = await api.checkTools(settings.value);
    }
  } catch (failure) {
    error.value = String((failure as Error).message);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="settings-layout">
    <div class="settings-header">
      <div>
        <h1>设置</h1>
        <p class="muted subtitle">{{ currentTabMeta.desc }}</p>
      </div>
      <div class="actions">
        <span v-if="feedback" class="feedback-text" role="status">{{ feedback }}</span>
        <button class="btn outline sm" type="button" @click="emit('close')">返回工作台</button>
        <button
          v-if="settings && activeTab !== 'shortcuts'"
          class="btn primary sm"
          type="button"
          :disabled="busy || !!picking"
          @click="submit('save')"
        >
          {{ busy ? "保存中…" : "保存设置" }}
        </button>
      </div>
    </div>

    <p v-if="error" class="message" role="alert"><UiIcon name="CircleAlert" />{{ error }}</p>

    <div class="settings-body">
      <nav class="settings-nav" aria-label="设置分类">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          type="button"
          class="settings-nav-item"
          :aria-current="activeTab === tab.id ? 'page' : undefined"
          @click="
            activeTab = tab.id;
            feedback = '';
          "
        >
          {{ tab.label }}
        </button>
      </nav>

      <div class="settings-content">
        <template v-if="settings">
          <!-- Tab 1: Tools & Output -->
          <form v-if="activeTab === 'tools'" class="tab-form" @submit.prevent="submit('save')">
            <label>
              <span class="label-inline">FFmpeg <InfoTip text="留空则自动从系统 PATH 查找" /></span>
              <div class="path-field">
                <input
                  v-model="settings.ffmpeg"
                  placeholder="留空则使用 PATH"
                  :disabled="busy || picking === 'ffmpeg'"
                  @input="resetCheck"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('ffmpeg', 'file', 'exe')"
                >
                  {{ picking === "ffmpeg" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <label>
              <span class="label-inline">ffprobe <InfoTip text="留空则自动从系统 PATH 查找" /></span>
              <div class="path-field">
                <input
                  v-model="settings.ffprobe"
                  placeholder="留空则使用 PATH"
                  :disabled="busy || picking === 'ffprobe'"
                  @input="resetCheck"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('ffprobe', 'file', 'exe')"
                >
                  {{ picking === "ffprobe" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <label>
              <span class="label-inline">
                压制视频输出目录
                <InfoTip text="留空则保存到应用数据目录的 exports 文件夹；压制时自动以 _修订版 递增命名，绝不覆盖原视频" />
              </span>
              <div class="path-field">
                <input
                  v-model="settings.export_dir"
                  placeholder="留空则使用默认项目导出目录"
                  :disabled="busy || picking === 'export_dir'"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('export_dir', 'folder')"
                >
                  {{ picking === "export_dir" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <div class="actions">
              <button
                class="btn outline sm"
                type="button"
                :disabled="busy || !!picking"
                @click="submit('check')"
              >
                检测媒体工具
              </button>
            </div>

            <dl v-if="visibleTools.length" class="tool-results">
              <div v-for="tool in visibleTools" :key="tool.name" class="tool-item">
                <dt>{{ tool.name }}</dt>
                <dd :class="{ 'is-err': !!tool.error }">{{ tool.version || tool.error }}</dd>
                <dd v-if="tool.path" class="muted mono">{{ tool.path }}</dd>
              </div>
            </dl>
          </form>

          <!-- Tab 2: Speech Recognition (ASR) -->
          <form v-else-if="activeTab === 'asr'" class="tab-form" @submit.prevent="submit('save')">
            <label>
              识别引擎
              <select v-model="settings.asr_engine" :disabled="busy" @change="resetCheck">
                <option value="faster-whisper-xxl">Faster-Whisper-XXL (独立可执行程序)</option>
                <option value="faster-whisper-python">faster-whisper (本地 Python 环境)</option>
              </select>
            </label>

            <label v-if="settings.asr_engine === 'faster-whisper-xxl'">
              <span class="label-inline">
                Faster-Whisper-XXL 程序路径
                <InfoTip text="选择 faster-whisper-xxl.exe 的绝对路径，留空则从 PATH 查找" />
              </span>
              <div class="path-field">
                <input
                  v-model="settings.asr_xxl_path"
                  placeholder="例如 D:\Tools\Faster-Whisper-XXL\faster-whisper-xxl.exe"
                  :disabled="busy || picking === 'asr_xxl_path'"
                  @input="resetCheck"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('asr_xxl_path', 'file', 'exe')"
                >
                  {{ picking === "asr_xxl_path" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <label v-else>
              <span class="label-inline">
                Python 解释器路径
                <InfoTip text="选择已安装 faster-whisper 的独立 Python 虚拟环境 python.exe" />
              </span>
              <div class="path-field">
                <input
                  v-model="settings.asr_python"
                  placeholder="例如 D:\Envs\asr\Scripts\python.exe"
                  :disabled="busy || picking === 'asr_python'"
                  @input="resetCheck"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('asr_python', 'file', 'exe')"
                >
                  {{ picking === "asr_python" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <label>
              <span class="label-inline">
                Whisper 模型目录
                <InfoTip text="选择本地 Whisper 模型文件夹或其上级 models 目录，不会自动联网下载" />
              </span>
              <div class="path-field">
                <input
                  v-model="settings.asr_model_dir"
                  placeholder="例如 D:\SubtitleModels\faster-whisper-large-v2"
                  :disabled="busy || picking === 'asr_model_dir'"
                  @input="resetCheck"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  :disabled="busy || !!picking"
                  @click="browsePath('asr_model_dir', 'folder')"
                >
                  {{ picking === "asr_model_dir" ? "选择中…" : "浏览…" }}
                </button>
              </div>
            </label>

            <div class="field-grid-3">
              <label>
                源语言
                <select v-model="settings.asr_language" :disabled="busy">
                  <option value="ja">日语 (ja)</option>
                  <option value="zh">中文 (zh)</option>
                  <option value="en">英语 (en)</option>
                  <option value="auto">自动检测</option>
                </select>
              </label>
              <label>
                推理设备
                <select v-model="settings.asr_device" :disabled="busy" @change="handleDeviceChange">
                  <option value="cpu">CPU</option>
                  <option value="cuda">CUDA (NVIDIA)</option>
                  <option value="auto">自动</option>
                </select>
              </label>
              <label>
                <span class="label-inline">
                  计算精度
                  <InfoTip
                    :text="`int8：占用最小、速度最快，CPU 推理首选\nfloat16：精度与速度均衡，NVIDIA CUDA 推荐\nint8_float16：GPU 省显存折中方案，显存吃紧时可选\nfloat32：最高精度但最慢，仅在低精度异常时使用`"
                  />
                </span>
                <select v-model="settings.asr_compute_type" :disabled="busy">
                  <option value="int8">int8</option>
                  <option value="float16">float16</option>
                  <option value="int8_float16">int8_float16</option>
                  <option value="float32">float32</option>
                </select>
              </label>
            </div>

            <label v-if="settings.asr_engine === 'faster-whisper-xxl'">
              <span class="label-inline">
                说话人分离
                <InfoTip
                  :text="`关闭：仅识别台词、速度最快，角色手工标注\npyannote_v3.1：主流通用分离模型，适合安静对话与清晰访谈\nreverb_v1：Rev 开源微调模型，抗环境音/混响/BGM 干扰通常更稳\n注：开启需 Faster-Whisper-XXL 具备对应分离模型，结果会汇总到「角色」页`"
                />
              </span>
              <select v-model="settings.asr_diarize" :disabled="busy">
                <option value="">关闭（仅识别台词，角色人工标注）</option>
                <option value="pyannote_v3.1">开启 · pyannote_v3.1</option>
                <option value="reverb_v1">开启 · reverb_v1</option>
              </select>
            </label>

            <div class="actions">
              <button
                class="btn outline sm"
                type="button"
                :disabled="busy || !!picking"
                @click="submit('check')"
              >
                检测识别环境与模型
              </button>
            </div>

            <dl v-if="visibleTools.length" class="tool-results">
              <div v-for="tool in visibleTools" :key="tool.name" class="tool-item">
                <dt>{{ tool.name }}</dt>
                <dd :class="{ 'is-err': !!tool.error }">{{ tool.version || tool.error }}</dd>
                <dd v-if="tool.path" class="muted mono">{{ tool.path }}</dd>
              </div>
            </dl>
          </form>

          <!-- Tab 3: Auto Translation -->
          <form
            v-else-if="activeTab === 'translate'"
            class="tab-form"
            autocomplete="off"
            @submit.prevent="submit('save')"
          >
            <div class="field-grid">
              <label>
                <span class="label-inline">
                  接口地址 (Base URL)
                  <InfoTip text="支持本地模型服务（如 Ollama http://127.0.0.1:11434/v1）或远程 OpenAI 兼容 API；使用远程接口时会将台词原文发送至该地址" />
                </span>
                <input
                  v-model="settings.translate_base_url"
                  name="wb_translate_base_url"
                  autocomplete="off"
                  placeholder="例如 http://127.0.0.1:11434/v1"
                  :disabled="busy"
                />
              </label>
              <label>
                模型名称
                <input
                  v-model="settings.translate_model"
                  name="wb_translate_model"
                  autocomplete="off"
                  placeholder="例如 qwen2.5:14b 或 gpt-4o-mini"
                  :disabled="busy"
                />
              </label>
            </div>

            <label>
              <span class="label-inline">
                API Key
                <InfoTip text="仅保存在本机 SQLite，界面不回显明文；本地 Ollama 等无鉴权服务可留空" />
              </span>
              <div class="path-field">
                <input
                  v-model="settings.translate_api_key"
                  :type="showApiKey ? 'text' : 'password'"
                  name="wb_translate_token"
                  autocomplete="new-password"
                  :placeholder="settings.translate_api_key_set ? '已保存密钥（留空保持不变）' : '本地模型可留空'"
                  :disabled="busy"
                />
                <button
                  class="btn outline sm"
                  type="button"
                  @click="showApiKey = !showApiKey"
                >
                  {{ showApiKey ? "隐藏" : "显示" }}
                </button>
              </div>
            </label>

            <label>
              <span class="label-inline">
                术语表
                <InfoTip text="每行一条「原文=译文」（例如 アリス=有珠），翻译时自动注入提示词" />
              </span>
              <textarea
                v-model="settings.translate_glossary"
                rows="6"
                placeholder="每行一条，例如：&#10;アリス=有珠&#10;青子=青子"
                :disabled="busy"
              />
            </label>
          </form>

          <!-- Tab 4: Keyboard Shortcuts -->
          <div v-else class="tab-form">
            <div class="shortcut-list">
              <div class="shortcut-row">
                <div>
                  <div class="shortcut-name">上一句</div>
                  <div class="muted shortcut-desc">切换到上一条字幕并同步跳转视频播放点</div>
                </div>
                <input
                  class="shortcut-input mono"
                  readonly
                  :value="recording === 'prevCue' ? '请按下组合键…' : formatShortcutLabel(shortcuts.prevCue)"
                  @focus="recording = 'prevCue'"
                  @blur="recording = ''"
                  @keydown="recordShortcut('prevCue', $event)"
                />
              </div>

              <div class="shortcut-row">
                <div>
                  <div class="shortcut-name">下一句</div>
                  <div class="muted shortcut-desc">切换到下一条字幕，在译文输入框打字时也可直接触发</div>
                </div>
                <input
                  class="shortcut-input mono"
                  readonly
                  :value="recording === 'nextCue' ? '请按下组合键…' : formatShortcutLabel(shortcuts.nextCue)"
                  @focus="recording = 'nextCue'"
                  @blur="recording = ''"
                  @keydown="recordShortcut('nextCue', $event)"
                />
              </div>
            </div>

            <div>
              <button class="btn outline sm" type="button" @click="resetShortcuts">
                恢复默认快捷键
              </button>
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings-layout {
  max-width: 920px;
  margin: 0 auto;
  display: grid;
  gap: 20px;
}
.settings-header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.subtitle {
  margin-top: 4px;
  font-size: 13px;
}
.feedback-text {
  font-size: 12px;
  color: var(--ok-ink);
  font-weight: 500;
}
.settings-body {
  display: grid;
  grid-template-columns: 180px minmax(0, 1fr);
  gap: 28px;
  align-items: start;
}
.settings-nav {
  display: grid;
  gap: 4px;
}
.settings-nav-item {
  width: 100%;
  text-align: left;
  padding: 8px 12px;
  border: 0;
  border-radius: var(--radius);
  background: transparent;
  color: var(--muted);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
}
.settings-nav-item:hover {
  background: var(--subtle);
  color: var(--text);
}
.settings-nav-item[aria-current="page"] {
  background: var(--accent-subtle);
  color: var(--accent);
  font-weight: 600;
}
.settings-content {
  min-width: 0;
}
.tab-form {
  display: grid;
  gap: 16px;
  max-width: 640px;
}
.field-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
.tool-item {
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--subtle);
}
.is-err {
  color: var(--stale-ink);
}
.shortcut-list {
  display: grid;
  border-top: 1px solid var(--border);
}
.shortcut-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 0;
  border-bottom: 1px solid var(--border);
}
.shortcut-name {
  font-size: 13px;
  font-weight: 600;
}
.shortcut-desc {
  font-size: 12px;
  margin-top: 2px;
}
.shortcut-input {
  width: 148px;
  text-align: center;
  cursor: pointer;
}
@media (max-width: 720px) {
  .settings-body {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
  .settings-nav {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .settings-nav-item {
    width: auto;
  }
  .field-grid-3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
