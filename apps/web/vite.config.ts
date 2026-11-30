import vue from "@vitejs/plugin-vue";
import UnoCSS from "unocss/vite";
import { defineConfig } from "vite-plus";

export default defineConfig({
  plugins: [vue(), UnoCSS()],
  server: {
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
  },
  build: { outDir: "../server/web/dist", emptyOutDir: true },
});
