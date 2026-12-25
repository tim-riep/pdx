import { expect, test } from "@playwright/test";

test("Designer startet und spricht mit dem Backend", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle(/pdx Designer$/);
  await expect(page.getByTestId("status")).toContainText("engine");
  await expect(page.getByRole("tab", { name: "Design" })).toHaveAttribute("aria-selected", "true");
  await page.getByRole("tab", { name: "Preview" }).click();
  await expect(page.getByRole("tab", { name: "Preview" })).toHaveAttribute("aria-selected", "true");
});
