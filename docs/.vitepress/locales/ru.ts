export const russianNavigation = [
  {text: 'Установка', link: '/installation'},
  {text: 'Первый проект', link: '/guide'},
  {text: 'Команды', link: '/cli'},
  {text: 'Эксплуатация и CI', link: '/operations'},
  {text: 'Интеграция Go', link: '/sdk'},
  {text: 'Архитектура', link: '/architecture'},
  {text: 'Справочник демосервиса', link: '/reference/generated/'},
  {text: 'Навыки для ИИ', link: '/skills'}
]

export const russianTheme = {
  docFooter: {prev: 'Предыдущая страница', next: 'Следующая страница'},
  outline: {label: 'На этой странице'},
  returnToTopLabel: 'Наверх',
  sidebarMenuLabel: 'Меню',
  darkModeSwitchLabel: 'Оформление',
  langMenuLabel: 'Язык',
  search: {
    provider: 'local' as const,
    options: {
      translations: {
        button: {buttonText: 'Поиск', buttonAriaLabel: 'Поиск'},
        modal: {
          noResultsText: 'Ничего не найдено',
          resetButtonTitle: 'Очистить запрос',
          footer: {selectText: 'выбрать', navigateText: 'перемещение', closeText: 'закрыть'}
        }
      }
    }
  }
}
