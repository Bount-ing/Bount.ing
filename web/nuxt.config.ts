// Web layer of Bount.ing (docs/SPEC.md): Vue 3 rendered on the server by
// Nuxt. It reads the Go API server-side through apiBase (internal address)
// and in the browser through same-origin /api (the reverse proxy routes it).
export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  ssr: true,
  devtools: { enabled: false },
  css: ['~/assets/main.css'],
  runtimeConfig: {
    // Server-only. Override with NUXT_API_BASE.
    apiBase: 'http://127.0.0.1:8091',
    public: {
      // Shown on the privacy page; set at deploy time (NUXT_PUBLIC_*).
      controllerName: '',
      controllerTaxId: '',
      contactEmail: '',
    },
  },
  nitro: {
    // In development only: forward /api to the Go API.
    devProxy: { '/api': { target: 'http://127.0.0.1:8091/api', changeOrigin: true } },
  },
  app: {
    head: {
      htmlAttrs: { lang: 'en' },
      title: 'Bount.ing · public bug bounty programs in one list',
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        { name: 'description', content: 'The public bug bounty programs of HackerOne, Bugcrowd, Intigriti and YesWeHack in one list, refreshed every hour.' },
        { name: 'theme-color', content: '#008888' },
      ],
      link: [
        { rel: 'icon', href: '/favicon.ico', sizes: 'any' },
        { rel: 'icon', type: 'image/png', sizes: '32x32', href: '/favicon-32x32.png' },
        { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      ],
    },
  },
})
