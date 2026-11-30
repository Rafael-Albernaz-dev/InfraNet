import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
export default defineConfig({
  plugins: [
    react(),
    {
      name: 'wails-runtime-virtual',
      apply: 'serve',
      resolveId(id) {
        if (id === '/wails/runtime.js') return '\0wails-runtime';
      },
      load(id) {
        if (id === '\0wails-runtime') {
          return `export const Call = {
  ByName: (name, ...args) => {
    const method = name.split('.').pop();
    const fn = globalThis.window?.go?.presentation?.App?.[method];
    return fn ? Promise.resolve(fn(...args)) : Promise.resolve(null);
  },
  ByID: () => Promise.resolve(null),
};`;
        }
      },
    },
  ],
  build: {
    rollupOptions: {
      external: ['/wails/runtime.js'],
    },
  },
  test: {
    environment: 'jsdom',
    pool: 'vmThreads',
    globals: true,
    testTimeout: 15000,
    setupFiles: ['./src/test-setup.ts'],
    restoreMocks: true,
  },
});
