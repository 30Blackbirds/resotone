// The site's own words. All others come from Resotone.

export const words = {
  en: {
    skip: 'Skip to the content',
    menu: 'Menu',
    mainMenu: 'Main',
    footerMenu: 'More pages',
    languages: 'Language',
    toDark: 'Use the dark theme',
    toLight: 'Use the light theme',
    home: 'Go to the front page',
    missing: { title: 'This page is not here', text: 'It may have a new address, or it has been taken down.' },
    down: { title: 'We will be back shortly', text: 'The content cannot be shown right now. Please try again in a few minutes.' },
  },
  da: {
    skip: 'Gå til indholdet',
    menu: 'Menu',
    mainMenu: 'Hovedmenu',
    footerMenu: 'Flere sider',
    languages: 'Sprog',
    toDark: 'Brug det mørke tema',
    toLight: 'Brug det lyse tema',
    home: 'Gå til forsiden',
    missing: { title: 'Siden findes ikke', text: 'Den kan have fået en ny adresse, eller den er taget ned.' },
    down: { title: 'Vi er snart tilbage', text: 'Indholdet kan ikke vises lige nu. Prøv igen om et par minutter.' },
  },
} satisfies Record<Language, unknown>
