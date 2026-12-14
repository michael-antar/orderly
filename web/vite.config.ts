import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import path from 'path';
import { VitePWA } from 'vite-plugin-pwa';
import removeConsole from 'vite-plugin-remove-console';
import { defineConfig } from 'vitest/config';

// https://vite.dev/config/
export default defineConfig({
  base: '/app/',
  envDir: '..',
  server: {
    proxy: {
      '/api/': 'http://localhost:8080',
    },
  },
  plugins: [
    react(),
    tailwindcss(),
    removeConsole({
      includes: ['log', 'group', 'groupCollapsed', 'groupEnd'],
    }),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: ['favicon.svg'],
      manifest: {
        name: 'Orderly',
        short_name: 'Orderly',
        description: 'Organize, rank, and compare your collections',
        theme_color: '#28a745',
        background_color: '#ffffff',
        display: 'standalone',
        id: '/',
        scope: '/app/',
        start_url: '/app/',
        icons: [
          {
            src: '/app/pwa-192x192.png',
            sizes: '192x192',
            type: 'image/png',
          },
          {
            src: '/app/pwa-512x512.png',
            sizes: '512x512',
            type: 'image/png',
          },
          {
            src: '/app/pwa-512x512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'maskable',
          },
        ],
      },
    }),
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  test: {
    globals: true,
    environment: 'node',
  },
});
