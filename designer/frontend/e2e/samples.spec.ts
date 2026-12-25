import { expect, test } from "@playwright/test";
import { openMuster } from "./helpers";

test("Beispieldaten wählen und Randfälle erzeugen", async ({ page }) => {
  await openMuster(page, true);
  await page.getByRole("tab", { name: "Samples" }).click();
  const panel = page.getByTestId("samples");
  const rechnung = panel.locator('[data-sample="samples/rechnung.xml"]');
  await expect(rechnung.getByRole("radio")).toBeChecked();

  // Minimal edge case: without the optional IBAN the GiroCode fails.
  await panel.getByRole("button", { name: "Minimal" }).click();
  const minimal = panel.locator('[data-sample="samples/edge-minimal.xml"]');
  await expect(minimal.getByRole("radio")).toBeChecked();
  const problems = page.getByTestId("problems");
  await expect(problems).toContainText("GiroCode");
  await expect(problems.locator('button[data-ref="girocode"]')).toBeVisible();

  // Back to the invoice, the selection survives a change of the view.
  await rechnung.getByRole("radio").check();
  await expect(problems).not.toContainText("GiroCode");
  await page.getByRole("tab", { name: "Design" }).click();
  await page.getByRole("tab", { name: "Preview" }).click();
  await expect(page.locator("[data-page]")).toHaveCount(3);
  await expect(rechnung.getByRole("radio")).toBeChecked();

  // Remove and undo.
  await minimal.getByRole("button", { name: "Remove sample data" }).click();
  await expect(minimal).toHaveCount(0);
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(minimal).toBeVisible();
});
