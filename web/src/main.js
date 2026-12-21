import { mount } from 'svelte'
import 'bootstrap/dist/css/bootstrap.min.css'
import './app.css'
import App from './App.svelte'

// The session cookie is HTTPS-only unless the owner allowed plain HTTP at
// home (Settings → Connection, WEB-010). Otherwise a page opened over plain
// HTTP (for example from DSM used on port 5000) could never stay signed in, so
// it switches to HTTPS first. Loopback addresses are left alone for development.
const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)

async function plainHTTPAllowed() {
  try {
    const r = await fetch('api/v1/version', { headers: { Accept: 'application/json' } })
    return r.ok && (await r.json()).web_plain_http === true
  } catch {
    return false
  }
}

function start() {
  // Bootstrap colour mode follows the system setting (WEB-090).
  const dark = matchMedia('(prefers-color-scheme: dark)')
  const setTheme = () => (document.documentElement.dataset.bsTheme = dark.matches ? 'dark' : 'light')
  setTheme()
  dark.addEventListener('change', setTheme)
  mount(App, { target: /** @type {HTMLElement} */ (document.getElementById('app')) })
}

if (location.protocol === 'http:' && !loopback) {
  plainHTTPAllowed().then((ok) => {
    if (ok) start()
    else location.replace('https://' + location.hostname + location.pathname + location.search + location.hash)
  })
} else {
  start()
}
