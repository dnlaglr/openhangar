import { expect, test } from "@playwright/test";

test("shows engine info, streams events and echoes over the terminal socket", async ({ page }) => {
  await page.goto("/");

  await expect(page.getByRole("region", { name: "Engine" })).toContainText(/PID\s*\d+/);

  const events = page.getByRole("list", { name: "Event log" }).getByRole("listitem");
  await expect(events.filter({ hasText: "hello" })).toHaveCount(1);
  await expect(events.filter({ hasText: "heartbeat" }).first()).toBeVisible();

  await page.getByRole("textbox", { name: "Message" }).fill("ping from e2e");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("list", { name: "Echo replies" })).toContainText("ping from e2e");
});
