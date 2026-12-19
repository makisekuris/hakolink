import { ViteSSG } from 'vite-ssg'
import favicon from '../../../assets/Web/favicon.svg'
import App from './App.vue'
import { home } from './i18n/home'
import { browserLanguage, languageAt, languages, localeKey, siteRootKey } from './i18n/locale'
import LandingPage from './pages/LandingPage.vue'
import './style.css'

const clientPath = import.meta.env.SSR ? '/' : location.pathname
const current = languageAt(clientPath)
if (!import.meta.env.SSR && !current) {
  const preferred = browserLanguage()
  if (preferred.code !== 'en') {
    location.replace(`.${preferred.path}${location.search}${location.hash}`)
  }
}

export const createApp = ViteSSG(
  App,
  {
    // Static hosting can put the site under a project path such as /hakolink/.
    base: import.meta.env.SSR ? '/' : new URL(current ? '../' : './', location.href).pathname,
    routes: ['/', ...languages.map(({ path }) => path)].map((path) => ({
      path,
      alias: `${path}index.html`,
      component: LandingPage,
    })),
  },
  ({ app, head, routePath }) => {
    const language = languageAt(routePath ?? clientPath)
    const locale = language?.code ?? 'en'
    app.provide(localeKey, locale)
    app.provide(siteRootKey, language ? '../' : './')
    head?.push({
      htmlAttrs: { lang: locale },
      title: home[locale].title,
      meta: [{ name: 'description', content: home[locale].description }],
      link: [
        { rel: 'icon', type: 'image/svg+xml', href: favicon },
        ...languages.map(({ code, path }) => ({
          rel: 'alternate',
          hreflang: code,
          href: `https://hakolink.misaguru.com${path}`,
        })),
        { rel: 'alternate', hreflang: 'x-default', href: 'https://hakolink.misaguru.com/' },
      ],
    })
  },
)
