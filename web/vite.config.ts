import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig, loadEnv } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'

// DevCatz mengganti port server Go dan menyesuaikan API_TARGET lewat environment variable.
const target = loadEnv('', '..', 'API_').API_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [
    {
      // Bits UI menulis gaya langsung di elemen, yang ditolak Content-Security-Policy. Diganti kelas yang setara.
      name: 'bits-ui-csp',
      enforce: 'pre',
      transform: (code, id) => (/bits-ui.*\.svelte$/.test(id) ? code.replaceAll('style="display: contents;"', 'class="contents"') : undefined),
    },
    svelte(),
    tailwindcss(),
    VitePWA({
      registerType: 'prompt',
      injectRegister: false,
      workbox: {
        // Hanya berkas aplikasi. Respons API sengaja tidak pernah disimpan.
        globPatterns: ['**/*.{js,css,html,svg,png}'],
        importScripts: ['/push.js'],
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/api\//],
      },
      manifest: {
        id: '/',
        name: 'Sprintline',
        short_name: 'Sprintline',
        description: 'Manajemen proyek yang ringan',
        lang: 'id',
        start_url: '/',
        display: 'standalone',
        background_color: '#eeeeec',
        theme_color: '#141413',
        icons: [
          { src: '/icon-192.png', sizes: '192x192', type: 'image/png' },
          { src: '/icon-512.png', sizes: '512x512', type: 'image/png' },
          { src: '/icon-maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
    }),
  ],
  resolve: {
    alias: [
      { find: '$lib', replacement: '/src/lib' },
      // Versi tanpa penggabung kelas: `cn` sudah melakukannya, jadi tidak perlu dimuat dua kali.
      { find: /^tailwind-variants$/, replacement: 'tailwind-variants/lite' },
    ],
  },
  server: { host: '127.0.0.1', port: 5173, proxy: { '^/api/': target } },
})
