import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { expect, test } from "@playwright/test";

test("creates and archives a workspace", async ({ page }) => {
  const repo = mkdtempSync(join(tmpdir(), "hangar-e2e-"));
  execFileSync("git", ["init", repo]);
  execFileSync("git", [
    "-C",
    repo,
    "-c",
    "user.name=e2e",
    "-c",
    "user.email=e2e@example.com",
    "commit",
    "--allow-empty",
    "-m",
    "init",
  ]);
  const name = basename(repo);

  await page.goto("/");
  const projects = page.getByRole("region", { name: "Projects" });
  await projects.getByRole("textbox", { name: "Repository path" }).fill(repo);
  await projects.getByRole("button", { name: "Add", exact: true }).click();

  const project = projects.getByRole("listitem", { name, exact: true });
  await project.getByRole("button", { name: `New workspace in ${name}` }).click();

  const workspace = project.getByRole("list", { name: `Workspaces of ${name}` }).getByRole("listitem");
  await expect(workspace).toContainText("ready");
  const path = (await workspace.getByRole("code").textContent()) ?? "";
  expect(existsSync(join(path, ".git"))).toBe(true);

  await workspace.getByRole("button", { name: /^Archive / }).click();
  await expect(workspace).toHaveCount(0);
  expect(existsSync(path)).toBe(false);

  await project.getByRole("button", { name: `Remove ${name}` }).click();
  await expect(project).toHaveCount(0);
});
