import { defineConfig, presetWind4 } from "unocss";

export default defineConfig({
  presets: [
    presetWind4({
      preflights: {
        reset: true,
      },
    }),
  ],
  theme: {
    font: {
      sans: '"Geist Variable", "Microsoft YaHei UI", "Yu Gothic UI", system-ui, sans-serif',
    },
    colors: {
      ink: "#181818",
      muted: "#6a6a6a",
      line: "#e8e8e9",
      field: "#d5d5d8",
      subtle: "#f6f6f7",
      accent: {
        DEFAULT: "#4c50a1",
        hover: "#41458c",
        subtle: "#eeeefa",
        border: "#d2d4f0",
      },
      ok: {
        bg: "#eef7f1",
        ink: "#1e6b3a",
      },
      warn: {
        bg: "#fdf5e6",
        ink: "#8a5600",
      },
      stale: {
        bg: "#fbeeee",
        ink: "#9e2a2b",
      },
    },
  },
  preflights: [
    {
      getCSS: () => `
        body {
          font-family: "Geist Variable", "Microsoft YaHei UI", "Yu Gothic UI", system-ui, sans-serif;
          font-size: 14px;
          line-height: 1.5;
          color: #181818;
          background: #ffffff;
          min-width: 320px;
        }
        :focus-visible {
          outline: 2px solid #4c50a1;
          outline-offset: 2px;
        }
        dialog::backdrop {
          background: rgb(24 24 24 / 0.36);
        }
        .no-spin {
          appearance: textfield;
          -moz-appearance: textfield;
        }
        .no-spin::-webkit-inner-spin-button,
        .no-spin::-webkit-outer-spin-button {
          -webkit-appearance: none;
          margin: 0;
        }
        .color-swatch-input::-webkit-color-swatch-wrapper {
          padding: 0;
        }
        .color-swatch-input::-webkit-color-swatch {
          border: 1px solid rgb(0 0 0 / 0.16);
          border-radius: 4px;
        }
        @keyframes job-slide {
          0% { transform: translateX(-100%); }
          100% { transform: translateX(350%); }
        }
      `,
    },
  ],
  shortcuts: {
    // Buttons
    btn: "inline-flex items-center justify-center gap-1.5 min-h-9 px-3 rounded-lg border border-transparent bg-transparent text-14px leading-none font-medium text-ink whitespace-nowrap cursor-pointer select-none transition-colors disabled:opacity-50 disabled:cursor-default has-[>.ui-icon:first-child]:pl-2.25 has-[>.ui-icon:first-child]:pr-3.5",
    "btn-sm":
      "min-h-7.5 px-2.5 text-13px has-[>.ui-icon:first-child]:pl-1.75 has-[>.ui-icon:first-child]:pr-2.75",
    "btn-primary": "bg-accent text-white hover:not-disabled:bg-accent-hover",
    "btn-outline": "bg-white border-field hover:not-disabled:bg-subtle",
    "btn-ghost": "hover:not-disabled:bg-[#efeff1]",
    "btn-active": "bg-accent-subtle text-accent border-accent-border",
    "btn-icon": "w-9 !px-0",
    "btn-icon-sm": "w-7.5 !px-0",

    // Segmented controls
    "seg-tabs": "inline-flex items-center gap-0.5 p-0.5 rounded-lg bg-subtle border border-line",
    "seg-tab":
      "border-0 bg-transparent min-h-6.5 px-2.5 py-0.5 rounded-6px text-12px font-medium text-muted whitespace-nowrap cursor-pointer aria-[pressed=true]:bg-white aria-[pressed=true]:text-accent aria-[pressed=true]:shadow-[0_1px_2px_rgb(0_0_0/0.06)]",

    // Unified Figma-style form controls across the whole app
    "field-control":
      "w-full min-w-0 min-h-8 px-2.5 py-1.5 rounded-6px border border-transparent bg-subtle text-13px font-normal text-ink outline-none transition-colors hover:border-field focus:bg-white focus:border-accent placeholder:text-muted/75 disabled:opacity-50",
    "field-label": "min-w-0 grid gap-1.5 text-12px font-semibold text-ink",
    "label-inline": "inline-flex items-center gap-1.5",

    // Compact inspector controls (aligned with field-control surface)
    "fig-control":
      "h-7.5 min-h-7.5 px-2 rounded-6px border border-transparent bg-subtle text-12px font-normal text-ink outline-none transition-colors hover:border-field focus:bg-white focus:border-accent disabled:opacity-50",
    "fig-num":
      "flex items-center gap-1.5 h-7.5 px-2 rounded-6px border border-transparent bg-subtle transition-colors hover:border-field focus-within:bg-white focus-within:border-accent",
    "fig-num-input":
      "no-spin w-full min-w-0 h-full border-0 p-0 bg-transparent text-12px text-ink text-right tabular-nums outline-none",

    // Switches
    "switch-track":
      "relative w-7.5 h-4.5 p-0 border-0 rounded-full bg-field cursor-pointer shrink-0 transition-colors aria-[checked=true]:bg-accent",
    "switch-thumb":
      "block absolute top-0.5 left-0.5 size-3.5 rounded-full bg-white shadow-[0_1px_2px_rgb(0_0_0/0.16)] transition-transform",

    // Layout helpers
    "section-head": "flex items-center justify-between gap-2",
    "actions-row": "flex items-center flex-wrap gap-2",
    "msg-box": "flex items-center flex-wrap gap-2 px-3 py-2 rounded-lg bg-subtle text-13px break-words",
    "badge-pill": "inline-flex items-center px-1.75 py-0.5 rounded-full text-11px font-medium whitespace-nowrap",
  },
});
