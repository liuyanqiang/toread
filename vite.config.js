import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

const proxy = {
  '/api': { target: `http://127.0.0.1:${process.env.PORT || 4010}`, xfwd: true },
};

export default defineConfig({
  root: 'frontend',
  plugins: [react()],
  build: { outDir: '../build/frontend', emptyOutDir: true, reportCompressedSize: false },
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WEB_PORT || 5173),
    strictPort: true,
    headers: process.env.TOREAD_DEV_ID ? { 'X-Toread-Dev': process.env.TOREAD_DEV_ID } : {},
    proxy,
    fs: {
      deny: [
        '.env', '.env.*', '*.env', '*.{crt,pem,key}', '**/.git/**',
        '**/configs/**', '**/api/**', '**/database/**', '**/build/**',
      ],
    },
  },
  preview: { host: '127.0.0.1', port: 4173, proxy },
});
