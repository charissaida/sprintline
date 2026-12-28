// Dijalankan sebelum halaman digambar, agar mode gelap tidak didahului kilatan putih.
{
  const device = matchMedia('(prefers-color-scheme: dark)')
  window.applyTheme = () => {
    const choice = localStorage.getItem('theme')
    const dark = choice ? choice === 'dark' : device.matches
    document.documentElement.classList.toggle('dark', dark)
    document.querySelector('meta[name=theme-color]').content = dark ? '#0b0b0a' : '#141413'
  }
  applyTheme()
  device.addEventListener('change', applyTheme)
}
