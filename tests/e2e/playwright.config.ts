import { defineConfig, devices } from "@playwright/test";

/**
 * UI tests against the development environment.
 *
 * **They run against development, not against a fake server**: the address comes from `BASE_URL`, and
 * by default it is the development one through nginx, which is exactly what a person uses
 * (docs/environments.md, section 9.3). That way what is tested includes nginx, the backend and the
 * database, not only the browser.
 *
 * They run **inside a container** (`e2e` in `tests.yml`, with the browsers already installed): the
 * machine does not have Node and should not have it (AGENTS.md, agent rules).
 */
const isolatedChromium =
  process.env["ISOLATED_TESTS"] === "1"
    ? { launchOptions: { args: ["--host-resolver-rules=MAP frontend.localhost frontend"] } }
    : {};

export default defineConfig({
  testDir: "./specs",
  outputDir:
    process.env["ISOLATED_TESTS"] === "1"
      ? "/resultados/test-results"
      : "test-results",

  // What is done once before starting: **return the installation to local accounts**, so that a run
  // cut halfway does not leave the next one entering through AD (see `preparar.ts`).
  globalSetup: "./preparar.ts",
  // And at the end, the test accounts are switched off (docs/environments.md, section 9).
  globalTeardown: "./limpiar.ts",

  // A complete journey is worth more than twenty detail tests: it is not parallelized too much so
  // that two cases do not step on each other's data (both write to the same disposable database).
  fullyParallel: false,
  workers: 1,

  // If someone left a `test.only` behind, continuous integration has to fail, not pass silently
  // with the rest unexecuted.
  forbidOnly: !!process.env["CI"],

  retries: 0,

  // Development hot-reloads and the backend lives on the same machine: 5 s per assertion is tight
  // while the Angular server is rebuilding.
  expect: { timeout: 10_000 },

  reporter: [
    ["list"],
    [
      "html",
      {
        open: "never",
        outputFolder:
          process.env["ISOLATED_TESTS"] === "1"
            ? "/resultados/informe"
            : "informe",
      },
    ],
  ],

  // Screenshots and videos of failures are half the value of this layer: without them, a failure in
  // a browser you cannot see is an error message and nothing more.
  use: {
    baseURL: process.env["BASE_URL"] ?? "http://frontend.localhost:11001",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
    locale: "es-ES",
    timezoneId: "America/Bogota",
    // The product has to work at all three widths (docs/interface-and-experience.md, section 7).
    viewport: { width: 1280, height: 800 },
  },

  projects: [
    {
      name: "pc",
      testIgnore: /ui-matrix\.spec\.ts/,
      use: { ...devices["Desktop Chrome"], ...isolatedChromium },
    },
    {
      // The same journey on a mobile: the application has to **work** at all three widths, not just
      // fit (docs/interface-and-experience.md, section 7). On PC the mouse rules; here, the finger.
      name: "movil",
      testIgnore: /ui-matrix\.spec\.ts/,
      use: { ...devices["Pixel 7"], ...isolatedChromium },
    },
    {
      name: "matrix-mobile-small",
      testMatch: /ui-matrix\.spec\.ts/,
      use: {
        browserName: "chromium",
        viewport: { width: 320, height: 568 },
        hasTouch: true,
        isMobile: true,
        ...isolatedChromium,
      },
    },
    {
      name: "matrix-iphone",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { ...devices["iPhone 13"], baseURL: "http://frontend:11001" },
    },
    {
      name: "matrix-android",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { ...devices["Pixel 7"], ...isolatedChromium },
    },
    {
      name: "matrix-tablet",
      testMatch: /ui-matrix\.spec\.ts/,
      use: {
        browserName: "chromium",
        viewport: { width: 768, height: 1024 },
        hasTouch: true,
        ...isolatedChromium,
      },
    },
    {
      name: "matrix-tablet-wide",
      testMatch: /ui-matrix\.spec\.ts/,
      use: {
        browserName: "chromium",
        viewport: { width: 1024, height: 768 },
        hasTouch: true,
        ...isolatedChromium,
      },
    },
    {
      name: "matrix-laptop",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { browserName: "chromium", viewport: { width: 1366, height: 768 }, ...isolatedChromium },
    },
    {
      name: "matrix-desktop",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { browserName: "chromium", viewport: { width: 1920, height: 1080 }, ...isolatedChromium },
    },
    {
      name: "matrix-webkit",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { browserName: "webkit", viewport: { width: 1440, height: 900 }, baseURL: "http://frontend:11001" },
    },
    {
      name: "matrix-firefox",
      testMatch: /ui-matrix\.spec\.ts/,
      use: { browserName: "firefox", viewport: { width: 1440, height: 900 }, baseURL: "http://frontend:11001" },
    },
  ],
});
