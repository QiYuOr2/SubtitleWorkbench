<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from "vue";

export interface ContextMenuItem {
  label: string;
  danger?: boolean;
  disabled?: boolean;
  action: () => void;
}

const props = defineProps<{
  open: boolean;
  x: number;
  y: number;
  items: ContextMenuItem[];
}>();

const emit = defineEmits<{ close: [] }>();

const posStyle = computed(() => {
  const menuW = 156;
  const menuH = props.items.length * 32 + 12;
  const left = Math.max(8, Math.min(window.innerWidth - menuW - 8, props.x));
  const top = Math.max(8, Math.min(window.innerHeight - menuH - 8, props.y));
  return { left: `${Math.round(left)}px`, top: `${Math.round(top)}px` };
});

function handleKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && props.open) emit("close");
}

function handleGlobalClick() {
  if (props.open) emit("close");
}

onMounted(() => {
  window.addEventListener("keydown", handleKeydown);
  window.addEventListener("pointerdown", handleGlobalClick);
  window.addEventListener("scroll", handleGlobalClick, true);
  window.addEventListener("resize", handleGlobalClick);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleKeydown);
  window.removeEventListener("pointerdown", handleGlobalClick);
  window.removeEventListener("scroll", handleGlobalClick, true);
  window.removeEventListener("resize", handleGlobalClick);
});

function run(item: ContextMenuItem) {
  if (item.disabled) return;
  emit("close");
  item.action();
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed z-9999 min-w-38 p-1 rounded-lg border border-line bg-white shadow-[0_10px_28px_rgb(0_0_0/0.14)] grid gap-0.5"
      role="menu"
      :style="posStyle"
      @pointerdown.stop
      @contextmenu.prevent
    >
      <button
        v-for="(item, idx) in items"
        :key="idx"
        type="button"
        role="menuitem"
        class="w-full text-left px-2.5 py-1.5 border-0 rounded-6px bg-transparent text-12px font-medium cursor-pointer transition-colors disabled:opacity-45 disabled:cursor-default"
        :class="
          item.danger
            ? 'text-stale-ink hover:not-disabled:bg-stale-bg'
            : 'text-ink hover:not-disabled:bg-subtle'
        "
        :disabled="item.disabled"
        @click="run(item)"
      >
        {{ item.label }}
      </button>
    </div>
  </Teleport>
</template>
