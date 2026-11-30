export interface ShortcutConfig {
  nextCue: string;
  prevCue: string;
}

const STORAGE_KEY = "subtitle-workbench:shortcuts";

export const DEFAULT_SHORTCUTS: ShortcutConfig = {
  nextCue: "Alt+ArrowDown",
  prevCue: "Alt+ArrowUp",
};

export function loadShortcuts(): ShortcutConfig {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return { ...DEFAULT_SHORTCUTS };
    const parsed = JSON.parse(raw) as Partial<ShortcutConfig>;
    return {
      nextCue: typeof parsed.nextCue === "string" && parsed.nextCue ? parsed.nextCue : DEFAULT_SHORTCUTS.nextCue,
      prevCue: typeof parsed.prevCue === "string" && parsed.prevCue ? parsed.prevCue : DEFAULT_SHORTCUTS.prevCue,
    };
  } catch {
    return { ...DEFAULT_SHORTCUTS };
  }
}

export function saveShortcuts(config: ShortcutConfig) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(config));
  } catch {
    // Ignore storage errors in restricted environments
  }
}

export function eventToShortcut(event: KeyboardEvent): string | null {
  if (["Control", "Alt", "Shift", "Meta"].includes(event.key)) return null;
  const parts: string[] = [];
  if (event.ctrlKey) parts.push("Ctrl");
  if (event.altKey) parts.push("Alt");
  if (event.shiftKey) parts.push("Shift");
  if (event.metaKey) parts.push("Meta");
  const key = event.key.length === 1 ? event.key.toUpperCase() : event.key;
  parts.push(key);
  return parts.join("+");
}

export function formatShortcutLabel(shortcut: string): string {
  return shortcut
    .replace("ArrowDown", "↓")
    .replace("ArrowUp", "↑")
    .replace("ArrowLeft", "←")
    .replace("ArrowRight", "→")
    .replace("Enter", "↵");
}
