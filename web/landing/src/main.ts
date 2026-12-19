import { ViteSSG } from 'vite-ssg'
import favicon from '../../../assets/Web/favicon.svg'
import App from './App.vue'
import LandingPage from './pages/LandingPage.vue'
import './style.css'

export const createApp = ViteSSG(
  App,
  {
    // The same single-page build can be served at / or under a project path.
    base: import.meta.env.SSR ? '/' : new URL('.', window.location.href).pathname,
    routes: [{ path: '/', component: LandingPage }],
  },
  ({ head }) => {
    head?.push({
      htmlAttrs: { lang: 'zh-CN' },
      link: [{ rel: 'icon', type: 'image/svg+xml', href: favicon }],
    })
  },
)
