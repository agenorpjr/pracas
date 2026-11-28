import { defineConfig, devices } from "@playwright/test";

// O stack de dev expõe o app em https://localhost:8443 com certificado
// self-signed, por isso ignoreHTTPSErrors. A baseURL pode ser sobrescrita
// via E2E_BASE_URL (ex.: http://localhost:3000 para o Next direto).
const BASE_URL = process.env.E2E_BASE_URL ?? "https://localhost:8443";

export default defineConfig({
  testDir: "./tests",
  timeout: 60_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: BASE_URL,
    ignoreHTTPSErrors: true,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
