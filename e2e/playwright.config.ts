import { defineConfig } from '@playwright/test';

// O app real roda uma instância por vez (instância única do Wails): sem paralelismo.
export default defineConfig({
  testDir: './tests',
  workers: 1,
  fullyParallel: false,
  // No CI, o primeiro WebView2 de um runner novo pode levar mais de 30 s para
  // abrir (bandeja.spec, o primeiro arquivo, falhou assim): mais tempo para
  // abrir o app e 1 nova tentativa, que o relatório mostra como "flaky".
  timeout: process.env.CI ? 150_000 : 60_000,
  retries: process.env.CI ? 1 : 0,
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
