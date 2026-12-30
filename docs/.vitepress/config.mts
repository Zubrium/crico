import {defineConfig} from 'vitepress'
import {russianNavigation, russianTheme} from './locales/ru'

export default defineConfig({
  title: 'Crico',
  description: 'Проверка конфигурации сервисов на Go',
  lang: 'ru-RU',
  base: '/crico/',
  themeConfig: {
    ...russianTheme,
    sidebar: russianNavigation,
    socialLinks:[{icon:'github',link:'https://github.com/Zubrium/crico'}],
    footer:{message:'MIT License',copyright:'Copyright © 2026 Zubrium'}
  }
})
