import { spawnSync } from "node:child_process";
import { globSync } from "node:fs";

/** @type {Record<string, string[]>} */
const guards = {
  go: ["cmd/**/*.go", "internal/**/*.go"],
  proto: ["proto/**/*.proto"],
  sql: ["internal/store/queries/*.sql"],
};

const [guard = "", command] = process.argv.slice(2);
const patterns = guards[guard];

if (!patterns || !command) {
  console.error(`usage: node scripts/run-if.mjs <${Object.keys(guards).join("|")}> "<command>"`);
  process.exit(2);
}

if (globSync(patterns).length === 0) {
  console.log(`skipped, no ${guard} files: ${command}`);
  process.exit(0);
}

const { status } = spawnSync(command, { stdio: "inherit", shell: true });
process.exit(status ?? 1);
