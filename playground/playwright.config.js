import { defineConfig } from '@playwright/test';

export default defineConfig({
  webServer: {
    command: 'python3 -m http.server 8765 --bind 127.0.0.1 -d dist',
    url: 'http://127.0.0.1:8765/zacscript/',
  },
  use: {
    baseURL: 'http://127.0.0.1:8765/zacscript/',
    launchOptions: { executablePath: process.env.CHROME_PATH },
  },
});
