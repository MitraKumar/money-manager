import { defineConfig } from 'vite';

export default defineConfig({
  build: {
    outDir: '../internal/webassets/dist',
    emptyOutDir: true,
  },
  esbuild: { jsx: 'automatic' },
  server: {
    proxy: { '/api': 'http://localhost:8080' },
  },
});
