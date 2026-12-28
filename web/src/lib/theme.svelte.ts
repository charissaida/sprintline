declare global {
  /** Ada di public/theme.js, dimuat sebelum aplikasi. */
  function applyTheme(): void
}

export const themeNames = { light: 'Terang', dark: 'Gelap', system: 'Perangkat' } as const
export type Theme = keyof typeof themeNames

const read = () => (localStorage.getItem('theme') as Theme | null) ?? 'system'
export const theme = $state<{ value: Theme }>({ value: read() })

export function setTheme(value: Theme) {
  if (value === 'system') localStorage.removeItem('theme')
  else localStorage.setItem('theme', value)
  theme.value = value
  applyTheme()
}

// Tab lain yang terbuka ikut berubah.
addEventListener('storage', () => {
  theme.value = read()
  applyTheme()
})
