import { expect, test } from "@playwright/test";
import { dragData, muster } from "./helpers";

test("Tabelle mit Spalte, Kopf, Fuß, verbundener Zelle und Summe", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "New", exact: true }).first().click();
  await expect(page.getByTestId("doc-title")).toHaveText("New template");
  await expect(page.locator('[data-page="1"] canvas')).toBeVisible();
  await page.getByRole("tab", { name: "Data" }).click();
  await page.getByRole("button", { name: "Load XSD" }).click();
  const box = page.getByRole("dialog").getByRole("textbox");
  await box.fill(`${muster}/schema/invoice.xsd`);
  await box.press("Enter");
  const data = page.getByTestId("data");
  await data.locator('[data-path="d:invoice/d:items"] .twisty').click();
  await dragData(page, data.locator('[data-path="d:invoice/d:items/d:item"]'), page.locator('[data-page="1"]'), { x: 100, y: 200 });

  const inspector = page.getByTestId("inspector");
  const tools = page.getByTestId("table-tools");
  await expect(inspector.locator("header strong")).toHaveText("Table");

  // The header is created during dragging already. Add a column and footer.
  await expect(tools.getByRole("button", { name: "Add header" })).toHaveCount(0);
  await tools.getByRole("button", { name: "Column right" }).click();
  await tools.getByRole("button", { name: "Add footer" }).click();
  await expect(tools.getByRole("button", { name: "Add footer" })).toHaveCount(0);

  await page.getByRole("tab", { name: "Hierarchy" }).click();
  const tree = page.getByTestId("hierarchy");
  for (const id of ["item-footer", "item-footer-row"]) {
    await tree.getByRole("treeitem").filter({ has: page.locator(".id", { hasText: new RegExp(`^${id}$`) }) }).getByRole("button", { name: "Expand" }).click();
  }
  const cells = page.getByTestId("hierarchy").locator("button.name", { hasText: "Cell" }).filter({ hasText: /footer/ });
  await expect(cells).toHaveCount(6);

  // Nothing can be summed over the description.
  await cells.nth(1).click();
  await expect(inspector.locator("header strong")).toHaveText("Cell");
  await tools.getByRole("button", { name: "Total", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("can be totaled");

  // Over the amount it can.
  await cells.nth(4).click();
  await tools.getByRole("button", { name: "Total", exact: true }).click();
  await expect(inspector.locator("header strong")).toHaveText("Total");
  await expect(inspector.locator('[data-prop="of"] input')).toHaveValue(/amount/);

  // The first footer cell over two columns, undo restores it.
  await cells.nth(0).click();
  const span = tools.getByRole("spinbutton");
  await span.fill("2");
  await span.press("Tab");
  await expect(inspector.locator('[data-prop="colspan"] input')).toHaveValue("2");
  await expect(cells).toHaveCount(5);
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(cells).toHaveCount(6);
});
