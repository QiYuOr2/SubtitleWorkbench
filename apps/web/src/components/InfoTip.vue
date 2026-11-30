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
    class="inline-grid place-items-center size-3.75 rounded-full border border-field bg-white text-muted text-10px font-semibold leading-none cursor-help shrink-0 hover:border-accent hover:text-accent focus-visible:border-accent focus-visible:text-accent"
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
      class="fixed z-9999 max-w-75 whitespace-pre-line px-2.5 py-1.5 rounded-6px bg-ink text-white text-11px font-normal leading-relaxed pointer-events-none shadow-[0_6px_18px_rgb(0_0_0/0.22)]"
      role="tooltip"
      :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
    >
      {{ text }}
    </div>
  </Teleport>
</template>
