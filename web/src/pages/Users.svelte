<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { get, post, del } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'

  let users = $state(/** @type {Json[]} */ ([]))
  let devices = $state(/** @type {Json[]} */ ([]))
  let error = $state('')
  let pairing = $state(/** @type {Json | null} */ (null))
  let form = $state({ role: 'member', name: '', email: '', phone: '' })
  /** @type {Timer | undefined} */
  let timer
  async function load() {
    try {
      users = (await get('users')).users
      devices = (await get('devices')).devices
    } catch (e) {
      error = e.message
    }
  }
  load()

  /** @param {SubmitEvent} e */
  async function create(e) {
    e.preventDefault()
    error = ''
    try {
      await post('users', { ...form })
      form = { role: 'member', name: '', email: '', phone: '' }
      await load()
    } catch (err) {
      error = err.message
    }
  }

  /** @param {Json} u */
  async function pair(u) {
    error = ''
    try {
      /** @type {Json} */
      const code = { user: u, ...(await post('users/' + u.id + '/pairing-codes')) }
      pairing = code
      clearTimeout(timer)
      // close the QR when it expires; refresh the device list then
      timer = setTimeout(() => { pairing = null; load() }, Math.max(0, new Date(code.expires_at).getTime() - Date.now()))
    } catch (err) {
      error = err.message
    }
  }

  async function closePairing() {
    pairing = null
    clearTimeout(timer)
    await load()
  }

  /** @param {Json} u */
  async function removeUser(u) {
    if (!confirm(t('confirm_remove_user'))) return
    await del('users/' + u.id).catch((e) => (error = e.message))
    await load()
  }
  /** @param {Json} u */
  async function unpairAll(u) {
    await del('users/' + u.id + '/devices').catch((e) => (error = e.message))
    await load()
  }
  /** @param {Json} d */
  async function unpair(d) {
    if (!confirm(t('confirm_unpair'))) return
    await del('devices/' + d.id).catch((e) => (error = e.message))
    await load()
  }
</script>

<h1 class="h3 mb-3">{t('users_title')}</h1>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}

{#if pairing}
  <section class="card card-body pairing text-center mb-3" aria-labelledby="pair-h">
    <h2 id="pair-h" class="h5">{t('pair_title')} — {pairing.user.name}</h2>
    <div><img src={pairing.qr_png} alt={t('pair_title')} width="360" height="360" /></div>
    <p class="mt-2 mb-1">{t('pair_expires')}: {fmtDate(pairing.expires_at)}</p>
    <p class="text-body-secondary">{t('pair_help')}</p>
    <div><button class="btn btn-primary" onclick={closePairing}>{t('close')}</button></div>
  </section>
{/if}

<div class="table-responsive">
  <table class="list table align-middle">
    <thead><tr><th scope="col">{t('name')}</th><th scope="col">{t('role')}</th><th scope="col">{t('email')}</th><th scope="col">{t('devices')}</th><th scope="col"></th></tr></thead>
    <tbody>
      {#each users as u (u.id)}
        <tr>
          <th scope="row">{u.name}</th>
          <td>{t('role_' + u.role)}</td>
          <td>{u.email || ''} {u.phone || ''}</td>
          <td>{u.devices}</td>
          <td>
            <div class="d-flex flex-wrap gap-2 justify-content-end">
              <button class="btn btn-primary btn-sm" onclick={() => pair(u)}>{t('pair_phone')}</button>
              {#if u.devices}<button class="btn btn-outline-primary btn-sm" onclick={() => unpairAll(u)}>{t('unpair_all')}</button>{/if}
              {#if u.role !== 'owner'}<button class="btn btn-outline-danger btn-sm" onclick={() => removeUser(u)}>{t('remove_user')}</button>{/if}
            </div>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<form class="card card-body mb-4" onsubmit={create}>
  <h2 class="h5">{t('new_user')}</h2>
  <div class="row g-3">
    <div class="col-12"><p class="text-body-secondary mb-0">{t('new_user_help')}</p></div>
    <div class="col-12 col-md-4"><label class="form-label" for="u_name">{t('name')}</label><input class="form-control" id="u_name" bind:value={form.name} required maxlength="80" /></div>
    <div class="col-12 col-md-4"><label class="form-label" for="u_email">{t('email')}</label><input class="form-control" id="u_email" type="email" bind:value={form.email} /></div>
    <div class="col-12 col-md-4"><label class="form-label" for="u_phone">{t('phone')}</label><input class="form-control" id="u_phone" type="tel" bind:value={form.phone} /></div>
    <div class="col-12"><button class="btn btn-primary" type="submit">{t('create')}</button></div>
  </div>
</form>

<h2 class="h5">{t('devices')}</h2>
{#if !devices.length}<p>{t('no_devices')}</p>{:else}
  <div class="table-responsive">
    <table class="list table align-middle">
      <thead><tr><th scope="col">{t('device')}</th><th scope="col">{t('user')}</th><th scope="col">{t('paired_at')}</th><th scope="col">{t('last_used')}</th><th scope="col"></th></tr></thead>
      <tbody>
        {#each devices as d (d.id)}
          <tr><th scope="row">{d.name}</th><td>{d.user_name}</td><td>{fmtDate(d.paired_at)}</td><td>{fmtDate(d.last_used_at)}</td>
            <td class="text-end"><button class="btn btn-outline-danger btn-sm" onclick={() => unpair(d)}>{t('unpair')}</button></td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
