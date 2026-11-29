import { defineConfig } from "vite-plus";

export default defineConfig({
  defaultPackage: "./apps/web",
  fmt: { ignorePatterns: ["docs/**", "pnpm-lock.yaml"] },
  lint: { ignorePatterns: ["apps/server/web/**"] },
});
