;(function () {
  try {
    var t = localStorage.getItem('phleet-theme') || 'light'
    if (t === 'system') {
      t = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
    }
    document.documentElement.dataset.theme = t
    document.documentElement.style.colorScheme = t
  } catch (e) {
    document.documentElement.dataset.theme = 'light'
  }
})()
