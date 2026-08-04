import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: Boolean(process.env['CI']),
  retries: process.env['CI'] ? 2 : 0,
  reporter: process.env['CI'] ? [['github'], ['html', { open: 'never' }]] : 'line',
  workers: process.env['CI'] ? 1 : undefined,
  use: {
    baseURL: 'http://127.0.0.1:19000',
    launchOptions: process.env['CI'] ? {} : { executablePath: '/usr/bin/google-chrome' },
    trace: 'on-first-retry',
  },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1920, height: 1080 } } },
    { name: 'mobile', use: { viewport: { width: 390, height: 844 } } },
  ],
  webServer: {
    command:
      'npm run build && ./dist/taskpad -addr 127.0.0.1:19000 -data-dir /tmp/taskpad-playwright',
    cwd: '..',
    url: 'http://127.0.0.1:19000/api/v1/health',
    reuseExistingServer: !process.env['CI'],
    timeout: 120_000,
  },
});
