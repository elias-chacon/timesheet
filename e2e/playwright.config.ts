import { defineConfig } from '@playwright/test';

// O app real roda uma instância por vez (instância única do Wails): sem paralelismo.
export default defineConfig({
  testDir: './tests',
  workers: 1,
  fullyParallel: false,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  // No CI, o repórter "github" vira anotações do job: a falha aparece pela API
  // pública, sem login para ler o log.
  reporter: process.env.CI
    ? [['list'], ['github'], ['html', { open: 'never' }]]
    : [['list'], ['html', { open: 'never' }]],
  use: {
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
});
