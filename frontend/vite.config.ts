import { readFile } from "node:fs/promises";
import { join } from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

function devEngineInfo(): Plugin {
  return {
    name: "hangar-dev-engine-info",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use("/__hangar/engine.json", async (_req, res) => {
        const dataDir = process.env.HANGAR_DATA_DIR;

        try {
          if (!dataDir) throw new Error("HANGAR_DATA_DIR is not set");

          const info = JSON.parse(await readFile(join(dataDir, "engine.json"), "utf8"));
          res.setHeader("Content-Type", "application/json");
          res.end(JSON.stringify({ url: info.url, token: info.token }));
        } catch (err) {
          res.statusCode = 503;
          res.end(String(err));
        }
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), devEngineInfo()],
  server: { host: "127.0.0.1", port: Number(process.env.HANGAR_VITE_PORT ?? 5173), strictPort: true },
});
