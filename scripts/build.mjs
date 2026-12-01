import { spawnSync } from "node:child_process";

/** @param {string} command */
export function run(command) {
  const { status } = spawnSync(command, { stdio: "inherit", shell: true });
  if (status !== 0) process.exit(status ?? 1);
}

/**
 * @param {string} pkg
 * @param {{ out?: string, production?: boolean }} [options]
 */
export function goBuild(pkg, { out = "bin/", production = false } = {}) {
  const flags = production ? ["-trimpath", "-tags=production"] : [];
  if (production && process.platform === "win32") flags.push("-ldflags=-H=windowsgui");

  run(`go build ${flags.join(" ")} -o ${out} ${pkg}`);
}

if (import.meta.main) {
  const target = process.argv[2];
  if (target === "engine") {
    goBuild("./cmd/hangar", { production: true });
  } else if (target === "desktop") {
    run("pnpm --filter @openhangar/frontend build");
    goBuild("./cmd/desktop", { production: true });
  } else {
    console.error("usage: node scripts/build.mjs <engine|desktop>");
    process.exit(2);
  }
}
