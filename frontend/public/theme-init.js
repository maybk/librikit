// 首帧引导只应用缓存外观；语言由 i18n 初始化，配色的默认回退由 CSS 定义。
;(function () {
  var cfg = null
  try {
    cfg = JSON.parse(localStorage.getItem('librikit:appearance') || 'null')
  } catch {}
  var mode = cfg && cfg.mode
  var prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches
  var dark = mode === 'dark' || (mode !== 'light' && prefersDark)
  var root = document.documentElement
  root.classList.toggle('dark', !!dark)
  root.setAttribute('data-theme', dark ? 'dark' : 'light')
  if (cfg && typeof cfg.accent === 'string') root.setAttribute('data-accent', cfg.accent)
})()
