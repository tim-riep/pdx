import { expect, test } from "@playwright/test";

test("Struktur: Kinder einfügen, duplizieren, verschieben, löschen", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "New", exact: true }).first().click();
  await expect(page.getByTestId("doc-title")).toHaveText("New template");
  await page.getByRole("tab", { name: "Hierarchy" }).click();
  const tree = page.getByTestId("hierarchy");
  const menu = page.getByTestId("context-menu");
  // Only once the tree shows the new template, not still the previous one.
  await expect(tree.locator(".id", { hasText: /^template$/ })).toBeVisible();

  // Select the root, insert formats via the button.
  await tree.getByRole("button", { name: /^Template/ }).click();
  await tree.getByRole("button", { name: "Actions" }).click();
  await expect(menu).toBeVisible();
  await expect(menu.getByRole("menuitem", { name: "Delete" })).toBeDisabled();
  await menu.getByTestId("insert-formats").click();
  await expect(menu).toHaveCount(0);
  await expect(tree.getByRole("button", { name: /^Formats/ })).toBeVisible();
  await expect(page.getByTestId("inspector").locator("header strong")).toHaveText("Formats");

  // Right click on the root: insert styles.
  await tree.getByRole("button", { name: /^Template/ }).click({ button: "right" });
  await menu.getByTestId("insert-styles").click();
  await expect(tree.getByRole("button", { name: /^Styles/ })).toBeVisible();
  // Formats exist only once.
  await tree.getByRole("button", { name: /^Template/ }).click({ button: "right" });
  await expect(menu).toBeVisible();
  await expect(menu.getByTestId("insert-formats")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);

  // Duplicate, move and delete a style by keyboard.
  const stylesRow = tree.getByRole("treeitem").filter({ has: page.getByRole("button", { name: /^Styles$/ }) });
  await expect(stylesRow).toBeVisible();
  await expect(stylesRow.getByRole("button", { name: /^(Expand|Collapse)$/ })).toBeVisible();
  const expand = stylesRow.getByRole("button", { name: "Expand" });
  if (await expand.count()) await expand.click();
  const style = tree.getByRole("button", { name: /^Style\s/ });
  await expect(style).toHaveCount(1);
  await style.first().click();
  const first = (await style.first().locator(".id").textContent())!;
  await page.keyboard.press("ControlOrMeta+d");
  await expect(style).toHaveCount(2);
  // The tree changes with the event, the selection only with the answer to the call.
  const selected = page.getByTestId("inspector").locator("header code");
  await expect(selected).not.toHaveText(first);
  const copy = (await selected.textContent())!;
  await page.keyboard.press("Alt+ArrowUp");
  await expect(style.first().locator(".id")).toHaveText(copy);
  await page.keyboard.press("Delete");
  await expect(style).toHaveCount(1);
  await expect(style.first().locator(".id")).toHaveText(first);

  // Undo brings the copy back.
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(style).toHaveCount(2);
});
