<script>
  import { post, setCsrf } from '../lib/api.js'
  import { t } from '../lib/i18n.js'

  let { onSignedIn } = $props()
  let name = $state('')
  let password = $state('')
  let busy = $state(false)
  let error = $state('')

  /** @param {SubmitEvent} e */
  async function submit(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const r = await post('auth/login', { name, password })
      setCsrf(r.csrf_token)
      password = ''
      onSignedIn({ ...r.user, user_id: r.user.id, csrf_token: r.csrf_token })
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<main id="main" class="container py-5" tabindex="-1">
  <div class="row justify-content-center">
    <div class="col-12 col-sm-10 col-md-7 col-lg-5">
      <h1 class="h3 mb-3">{t('app')}</h1>
      <form onsubmit={submit} class="card card-body shadow-sm">
        <h2 class="h5 mb-3">{t('login_title')}</h2>
        <div class="mb-3">
          <label class="form-label" for="l_name">{t('login_name')}</label>
          <input id="l_name" class="form-control" bind:value={name} autocomplete="username" required />
        </div>
        <div class="mb-3">
          <label class="form-label" for="l_pw">{t('login_password')}</label>
          <input id="l_pw" class="form-control" type="password" bind:value={password} autocomplete="current-password" required minlength="8" />
        </div>
        {#if error}<div class="alert alert-danger py-2" role="alert">{error}</div>{/if}
        <button class="btn btn-primary w-100" type="submit" disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-2" aria-hidden="true"></span>{/if}{t('login_go')}</button>
        <p class="text-body-secondary small mt-3 mb-0">{t('login_help')}</p>
      </form>
    </div>
  </div>
</main>
