import { spawn } from "node:child_process";
import { join, resolve } from "node:path";
import { createInterface } from "node:readline";
import { goBuild } from "./build.mjs";

const desktop = process.argv.includes("--desktop");
const viteURL = "http://localhost:5173";
const wailsDevOrigin = "http://wails.localhost:5173";
const binDir = resolve("tmp/bin");
const exe = process.platform === "win32" ? ".exe" : "";
const env = {
  ...process.env,
  HANGAR_DATA_DIR: resolve("tmp/dev"),
  HANGAR_ENGINE_BIN: join(binDir, `hangar${exe}`),
  FRONTEND_DEVSERVER_URL: viteURL,
};

goBuild("./cmd/hangar", { out: `${binDir}/` });
if (desktop) goBuild("./cmd/desktop", { out: `${binDir}/` });

/** @type {import("node:child_process").ChildProcess[]} */
const services = [];

/**
 * @param {string} command
 * @param {string[]} args
 * @param {import("node:child_process").SpawnOptions} [options]
 */
function service(command, args, options) {
  const child = spawn(command, args, { env, stdio: "inherit", ...options });
  services.push(child);
  child.on("exit", (code) => {
    for (const other of services) if (other.exitCode === null) other.kill();
    process.exitCode = code ?? 1;
  });

  return child;
}

const engine = service(
  env.HANGAR_ENGINE_BIN,
  [
    "engine",
    "--data-dir",
    env.HANGAR_DATA_DIR,
    "--allow-origin",
    viteURL,
    "--allow-origin",
    wailsDevOrigin,
    "--heartbeat",
    "2s",
  ],
  { stdio: ["inherit", "inherit", "pipe"] },
);
await new Promise((ready) => {
  createInterface({ input: /** @type {import("node:stream").Readable} */ (engine.stderr) }).on("line", (line) => {
    console.error(line);
    if (line.includes("engine listening")) ready(undefined);
  });
});

service(process.execPath, ["node_modules/vite/bin/vite.js"], { cwd: "frontend" });

if (desktop) {
  const launchShell = () => {
    const shell = spawn(join(binDir, `desktop${exe}`), { env, stdio: "inherit" });
    shell.on("exit", () =>
      console.log("Shell exited; the engine keeps running. Press Enter to reopen, Ctrl+C to stop."),
    );
    return shell;
  };
  let shell = launchShell();

  createInterface({ input: process.stdin }).on("line", () => {
    if (shell.exitCode !== null) shell = launchShell();
  });
}
