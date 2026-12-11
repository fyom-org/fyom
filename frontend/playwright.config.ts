import { defineConfig, devices } from '@playwright/test';
import { join } from 'path';

const projectRoot = join(import.meta.dirname, '..');

export default defineConfig({
  testDir: './tests',
  testMatch: '**/*.e2e.test.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  webServer: {
    command: `cd "${join(projectRoot, 'frontend')}" && bun run build && cd "${projectRoot}" && rm -f build/test-e2e.db build/test-e2e.db-wal build/test-e2e.db-shm && CGO_ENABLED=0 go run ./cmd/fyom --db-path ${join(projectRoot, 'build', 'test-e2e.db')}`,
    url: 'http://127.0.0.1:27402',
    reuseExistingServer: true,
    timeout: 180_000,
    cwd: projectRoot,
  },
  use: {
    baseURL: 'http://127.0.0.1:27402',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
});
