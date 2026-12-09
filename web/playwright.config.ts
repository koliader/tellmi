import { defineConfig, devices } from "@playwright/test";

/*
 * Smoke tests of the main screens against a running stack (`make run` serves
 * the client on :3000 and the gateway on :8080). BASE_URL points elsewhere.
 * CHROMIUM_PATH runs an installed Chromium-based browser instead of the one
 * `npx playwright install chromium` downloads.
 */
export default defineConfig({
  testDir: "./tests",
  timeout: 30_000,
  retries: 0,
  reporter: "list",
  use: {
    baseURL: process.env.BASE_URL ?? "http://localhost:3000",
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "chromium",
      use: {
        ...devices["Desktop Chrome"],
        launchOptions: process.env.CHROMIUM_PATH
          ? { executablePath: process.env.CHROMIUM_PATH }
          : {},
      },
    },
  ],
});
