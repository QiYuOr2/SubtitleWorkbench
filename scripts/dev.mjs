import { spawn } from "node:child_process";
import { mkdtemp, rm, rmdir } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";
import { createServer } from "vite-plus";

const root = fileURLToPath(new URL("../", import.meta.url));
const web = join(root, "apps", "web");
const stop = new AbortController();
const stopped = new Promise((resolve) => {
  stop.signal.addEventListener("abort", resolve, { once: true });
});
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.once(signal, () => stop.abort());
}

function start(command, args, dev = false) {
  const child = spawn(command, args, {
    cwd: root,
    stdio: dev ? ["pipe", "pipe", "inherit"] : ["ignore", "inherit", "inherit"],
    signal: dev ? undefined : stop.signal,
  });
  if (dev) {
    stop.signal.addEventListener("abort", () => child.stdin.destroy(), { once: true });
  }
  child.on("error", (error) => {
    if (!stop.signal.aborted) console.error(error.message);
  });
  const finished = new Promise((resolve) => child.once("close", resolve));
  return { child, finished };
}

async function backendURL(backend) {
  const lines = createInterface({ input: backend.child.stdout });
  try {
    const address = await Promise.race([
      new Promise((resolve) => lines.once("line", resolve)),
      backend.finished.then(() => null),
    ]);
    if (typeof address !== "string" || !/^http:\/\/127\.0\.0\.1:\d+$/.test(address)) {
      throw new Error("Go API did not report its loopback address");
    }
    return address;
  } finally {
    lines.close();
  }
}

const temp = await mkdtemp(join(tmpdir(), "subtitle-workbench-dev-"));
const executable = join(temp, process.platform === "win32" ? "workbench.exe" : "workbench");
let backend;
let frontend;
let cleanup;
function closeBackend() {
  return (cleanup ??= (async () => {
    stop.abort();
    await backend?.finished;
    await rm(executable, { force: true });
    await rmdir(temp);
  })());
}

async function run() {
  console.log("Building the local Go API…");
  const build = start("go", ["build", "-o", executable, "./apps/server"]);
  const buildCode = await build.finished;
  if (stop.signal.aborted) return;
  if (buildCode !== 0) throw new Error("Go API build failed");
  backend = start(
    executable,
    [
      "-port",
      "0",
      "-dev-stdio",
      "-dev-origin",
      "http://127.0.0.1:5173",
      "-data",
      join(root, ".dev-data.local"),
    ],
    true,
  );
  const target = await backendURL(backend);
  if (stop.signal.aborted) return;
  frontend = await createServer({
    root: web,
    configFile: join(web, "vite.config.ts"),
    plugins: [
      {
        name: "subtitle-workbench:dev-shutdown",
        closeServer({ reason }) {
          if (reason !== "restart") return closeBackend();
        },
      },
    ],
    server: {
      open: true,
      proxy: { "/api": { target, changeOrigin: true } },
    },
  });
  if (stop.signal.aborted) return;
  await frontend.listen();
  frontend.printUrls();
  const exited = await Promise.race([backend.finished.then(() => true), stopped]);
  if (exited && !stop.signal.aborted) {
    throw new Error("Go API exited while the workbench was running");
  }
}

try {
  await run();
} catch (error) {
  if (!stop.signal.aborted) {
    console.error(error.message);
    process.exitCode = 1;
  }
} finally {
  await Promise.all([frontend?.close(), closeBackend()]);
}
