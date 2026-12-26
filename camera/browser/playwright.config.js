const { defineConfig } = require("@playwright/test");

module.exports = defineConfig({
  testDir: __dirname,
  // The tests share one receiver and its cameras.
  workers: 1,
  fullyParallel: false,
  timeout: 90_000,
  expect: { timeout: 20_000 },  // Several times what each thing takes, for a busy machine.
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [["list"], ["github"]] : "list",
  use: {
    // On GitHub, the Google Chrome that is on the machine. Elsewhere, what "npx playwright install chromium" brought.
    channel: process.env.CI ? "chrome" : undefined,
    viewport: { width: 1440, height: 900 },
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
  },
});
