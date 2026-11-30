<script setup lang="ts">
import { nextTick, ref } from "vue";

defineProps<{ text: string }>();

const trigger = ref<HTMLElement>();
const bubble = ref<HTMLElement>();
const open = ref(false);
const pos = ref({ left: 0, top: 0 });

async function show() {
  open.value = true;
  await nextTick();
  const rect = trigger.value?.getBoundingClientRect();
  const tip = bubble.value?.getBoundingClientRect();
  if (!rect || !tip) return;
  const pad = 8;
  const left = Math.max(
    pad,
    Math.min(window.innerWidth - tip.width - pad, rect.left + rect.width / 2 - tip.width / 2),
  );
  let top = rect.top - tip.height - 8;
  if (top < pad) top = rect.bottom + 8;
  pos.value = { left: Math.round(left), top: Math.round(top) };
}

function hide() {
  open.value = false;
}
</script>

<template>
  <span
    ref="trigger"
    class="info-tip"
    tabindex="0"
    :aria-label="text"
    @mouseenter="show"
    @mouseleave="hide"
    @focus="show"
    @blur="hide"
  >
    i
  </span>
  <Teleport to="body">
    <div
      v-if="open"
      ref="bubble"
      class="info-tip-bubble"
      role="tooltip"
      :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
    >
      {{ text }}
    </div>
  </Teleport>
</template>

<style scoped>
.info-tip {
  display: inline-grid;
  place-items: center;
  width: 15px;
  height: 15px;
  border-radius: 50%;
  border: 1px solid var(--field-border);
  background: #fff;
  color: var(--muted);
  font-size: 10px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
  flex-shrink: 0;
}
.info-tip:hover,
.info-tip:focus-visible {
  border-color: var(--accent);
  color: var(--accent);
}
</style>

<style>
.info-tip-bubble {
  position: fixed;
  z-index: 9999;
  max-width: 300px;
  white-space: pre-line;
  padding: 6px 10px;
  border-radius: 6px;
  background: #181818;
  color: #fff;
  font-size: 11px;
  font-weight: 400;
  line-height: 1.45;
  pointer-events: none;
  box-shadow: 0 6px 18px rgb(0 0 0 / 0.22);
}
</style>
