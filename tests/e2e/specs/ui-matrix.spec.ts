import { expect, test } from "@playwright/test";
import { entrar, FABRICA } from "../ayudas";

/** Common screens that must render, navigate and not overflow at every tested size. */
const VIEWS = [
  "/tickets",
  "/dashboard",
  "/users",
  "/settings",
  "/systems",
  "/tickets/categories",
  "/mail",
];

test.describe("Responsive UI matrix", () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, "Falta ADMIN_PASSWORD");
    await entrar(page, FABRICA.email, FABRICA.password);
  });

  for (const path of VIEWS) {
    test(`renders ${path} without horizontal overflow`, async ({ page }) => {
      await page.goto(path);
      await expect(page.locator("main").first()).toBeVisible();
      await expect(page.locator("body")).not.toHaveText("");
      const overflow = await page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      );
      expect(overflow).toBeLessThanOrEqual(1);
    });
  }

  test("keeps the ticket list actions reachable on the current width", async ({
    page,
  }) => {
    await page.goto("/tickets");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(
      page.getByRole("button", { name: /search|buscar/i }).first(),
    ).toBeVisible();
  });
});
