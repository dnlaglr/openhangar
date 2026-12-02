import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { expect, test } from "@playwright/test";

const tempDir = () => mkdtempSync(join(tmpdir(), "hangar-e2e-"));

test("adds and removes a project", async ({ page }) => {
  const repo = tempDir();
  execFileSync("git", ["init", repo]);
  const name = basename(repo);

  await page.goto("/");
  const projects = page.getByRole("region", { name: "Projects" });
  await projects.getByRole("textbox", { name: "Repository path" }).fill(repo);
  await projects.getByRole("button", { name: "Add", exact: true }).click();

  const item = projects.getByRole("listitem").filter({ hasText: name });
  await expect(item).toHaveCount(1);

  await item.getByRole("button", { name: `Remove ${name}` }).click();
  await expect(item).toHaveCount(0);
});

test("rejects a non-repo path", async ({ page }) => {
  await page.goto("/");
  const projects = page.getByRole("region", { name: "Projects" });
  await projects.getByRole("textbox", { name: "Repository path" }).fill(tempDir());
  await projects.getByRole("button", { name: "Add", exact: true }).click();

  await expect(projects.getByRole("alert")).toContainText("not a git repository");
});
