import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// `npm run build` writes straight into the Go server's embedded web dir.
// `npm run dev` proxies the API to a locally running Go server.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: { outDir: '../internal/httpapi/web', emptyOutDir: true },
  server: { proxy: { '/api': 'http://localhost:8080', '/health': 'http://localhost:8080' } },
});
