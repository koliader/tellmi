import { expect, test, type Page } from "@playwright/test";

// Any uncaught error on a page fails the test it happened in.
const watchErrors = (page: Page): string[] => {
  const errors: string[] = [];
  page.on("pageerror", (err) => errors.push(err.message));
  return errors;
};

test("home page renders", async ({ page }) => {
  const errors = watchErrors(page);
  await page.goto("/");
  await expect(page.locator("h1").first()).toBeVisible();
  expect(errors).toEqual([]);
});

test("posts feed renders", async ({ page }) => {
  const errors = watchErrors(page);
  await page.goto("/posts");
  await expect(page.getByRole("heading", { name: "Posts" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("login and register forms render", async ({ page }) => {
  const errors = watchErrors(page);
  await page.goto("/auth/login");
  await expect(page.locator("#username")).toBeVisible();
  await expect(page.locator("#password")).toBeVisible();

  await page.goto("/auth/register");
  await expect(page.locator("#email")).toBeVisible();
  expect(errors).toEqual([]);
});

test("admin area sends a visitor to login", async ({ page }) => {
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/auth\/login$/);
});

test("a new member registers and publishes a post", async ({ page }) => {
  const errors = watchErrors(page);
  const username = `smoke${Date.now()}`;
  const title = `Smoke post ${Date.now()}`;

  await page.goto("/auth/register");
  await page.locator("#username").fill(username);
  await page.locator("#password").fill("smoke-password");
  await page.locator("#email").fill(`${username}@example.test`);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/$/);

  await page.goto("/posts/create");
  await page.getByPlaceholder("Title").fill(title);
  await page
    .getByPlaceholder("Write your post description...")
    .fill("Written by the smoke test.");
  await page.getByRole("combobox").click();
  await page.getByRole("option").first().click();

  // The posts service learns about a new member from an event, so the first
  // submit can land before it has; retry until the post is accepted.
  await expect(async () => {
    await page.locator('button[type="submit"]').click();
    await expect(page).toHaveURL(/\/posts$/, { timeout: 2_000 });
  }).toPass({ timeout: 15_000 });

  await expect(page.getByText(title)).toBeVisible();
  expect(errors).toEqual([]);
});
