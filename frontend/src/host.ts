import type { EngineConnection } from "@openhangar/sdk";

const isWails = location.protocol === "wails:" || location.hostname === "wails.localhost";

export async function engineConnection(): Promise<EngineConnection> {
  if (isWails) {
    const shell = await import("../bindings/github.com/dnlaglr/openhangar/internal/shell");
    return shell.Service.EngineConnection();
  }

  const res = await fetch("/__hangar/engine.json");
  if (!res.ok) throw new Error(await res.text());

  return res.json();
}
