import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

const proxy = {
  '/api': { target: `http://127.0.0.1:${process.env.PORT || 4010}`, xfwd: true },
};

export default defineConfig({
  root: 'frontend',
  plugins: [react()],
  server: {
    host: '127.0.0.1', port: 5173, proxy,
    fs: { deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/backend/**', '**/release/**', '**/database/**', '**/build/**'] },
  },
  preview: { host: '127.0.0.1', port: 4173, proxy },
});
