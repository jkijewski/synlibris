<script>
  /** @import { Json, Timer } from './lib/types.js' */
  import { get, post, setCsrf, ApiError } from './lib/api.js'
  import { t } from './lib/i18n.js'
  import { route, go } from './lib/router.svelte.js'
  import { loadMedia } from './lib/media.svelte.js'
  import Login from './pages/Login.svelte'
  import Library from './pages/Library.svelte'
  import Item from './pages/Item.svelte'
  import Add from './pages/Add.svelte'
  import Settings from './pages/Settings.svelte'
  import Users from './pages/Users.svelte'
  import Import from './pages/Import.svelte'
  import Covers from './pages/Covers.svelte'
  import Recheck from './pages/Recheck.svelte'
  import Loans from './pages/Loans.svelte'
  import Wishlist from './pages/Wishlist.svelte'
  import Friend from './pages/Friend.svelte'
  import Series from './pages/Series.svelte'
  import Reports from './pages/Reports.svelte'

  let me = $state(/** @type {Json | null} */ (null))
  let checking = $state(true)
  let fatal = $state('')
  let menuOpen = $state(false)

  async function check() {
    try {
      const m = await get('auth/me')
      setCsrf(m.csrf_token)
      me = m
      loadHealth()
      loadMedia()
      loadOverdue()
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 401) fatal = t('offline_banner')
      me = null
    } finally {
      checking = false
    }
  }
  check()

  let version = $state('')
  get('version').then((v) => (version = v.package_version)).catch(() => {})

  // backup warning on every page (EXP-070): a failed check or no recent backup
  let backupWarning = $state('')
  function loadHealth() {
    get('health').then((h) => (backupWarning = h.backup?.warning || '')).catch(() => {})
  }

  // overdue count on the Loans link (LEND-080), refreshed on page changes
  let overdue = $state(0)
  function loadOverdue() {
    get('loans/due').then((d) => (overdue = d.overdue_count)).catch(() => {})
  }
  $effect(() => {
    route.path
    if (me) loadOverdue()
  })

  /** @param {Json} m */
  function signedIn(m) {
    me = m
    loadOverdue()
    loadHealth()
    loadMedia()
    if (!route.parts.length) go('/library')
  }

  async function logout() {
    try { await post('auth/logout') } catch {}
    setCsrf('')
    me = null
  }

  const nav = [
    ['/library', 'nav_library'],
    ['/series', 'nav_series'],
    ['/add', 'nav_add'],
    ['/loans', 'nav_loans'],
    ['/wishlist', 'nav_wishlist'],
    ['/reports', 'nav_reports'],
    ['/import', 'nav_import'],
    ['/covers', 'nav_covers'],
    ['/recheck', 'nav_recheck'],
    ['/users', 'nav_users'],
    ['/settings', 'nav_settings'],
  ]
</script>

<a class="skip btn btn-light" href="#main" onclick={(e) => { e.preventDefault(); document.getElementById('main')?.focus() }}>{t('skip')}</a>

{#if checking}
  <p class="text-center mt-5" role="status" aria-live="polite"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
{:else if !me}
  {#if fatal}<div class="alert alert-danger m-3" role="alert">{fatal}</div>{/if}
  <Login onSignedIn={signedIn} />
{:else}
  <header class="top navbar no-print navbar-expand-md" data-bs-theme="dark">
    <div class="container-xl">
      <span class="navbar-brand fw-bold">{t('app')}</span>
      <button class="navbar-toggler" type="button" aria-controls="mainnav" aria-expanded={menuOpen} aria-label="Menu" onclick={() => (menuOpen = !menuOpen)}>
        <span class="navbar-toggler-icon"></span>
      </button>
      <div class={['collapse navbar-collapse', { show: menuOpen }]} id="mainnav">
        <nav aria-label="Main" class="me-auto">
          <ul class="navbar-nav">
            {#each nav as [path, key]}
              <li class="nav-item">
                <a class={['nav-link', { active: route.path.startsWith(path) }]} href={'#' + path} aria-current={route.path.startsWith(path) ? 'page' : undefined} onclick={() => (menuOpen = false)}>{t(key)}{#if path === '/loans' && overdue}<span class="badge text-bg-danger ms-1">{overdue}<span class="visually-hidden"> {t('ln_overdue')}</span></span>{/if}</a>
              </li>
            {/each}
          </ul>
        </nav>
        <span class="navbar-text me-3">{me.name}</span>
        <button class="btn btn-outline-light btn-sm" onclick={logout}>{t('nav_logout')}</button>
      </div>
    </div>
  </header>
  <main id="main" class="container-xl py-3 pb-5" tabindex="-1">
    {#if backupWarning && route.parts[0] !== 'settings'}<div class="alert alert-warning py-2" role="alert">{backupWarning} <a href="#/settings">{t('nav_settings')} → {t('set_backups')}</a></div>{/if}
    {#if route.parts[0] === 'item' && route.parts[1]}
      {#key route.parts[1]}<Item id={route.parts[1]} />{/key}
    {:else if route.parts[0] === 'add'}
      <Add />
    {:else if route.parts[0] === 'settings'}
      <Settings />
    {:else if route.parts[0] === 'import'}
      <Import />
    {:else if route.parts[0] === 'covers'}
      <Covers />
    {:else if route.parts[0] === 'recheck'}
      {#key route.query.toString()}<Recheck />{/key}
    {:else if route.parts[0] === 'loans'}
      <Loans />
    {:else if route.parts[0] === 'wishlist'}
      <Wishlist />
    {:else if route.parts[0] === 'friend' && route.parts[1]}
      {#key route.parts[1]}<Friend id={route.parts[1]} />{/key}
    {:else if route.parts[0] === 'series'}
      <Series />
    {:else if route.parts[0] === 'reports'}
      <Reports />
    {:else if route.parts[0] === 'users'}
      <Users />
    {:else}
      {#key route.query.toString()}<Library />{/key}
    {/if}
  </main>
  {#if version}<footer class="no-print container py-3 small text-body-secondary">SynLibris {version}</footer>{/if}
{/if}
