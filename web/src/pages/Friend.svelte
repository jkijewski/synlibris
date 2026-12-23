<script>
  // A friend's page (LEND-020): details, what they have from us, what we have
  // from them, history. Contact details are shown, never opened in other apps.
  /** @import { Json } from '../lib/types.js' */
  import { api, get, del } from '../lib/api.js'
  import { t } from '../lib/i18n.js'
  import { go } from '../lib/router.svelte.js'
  import LoanRow from '../lib/LoanRow.svelte'

  let { id } = $props()
  let page = $state(/** @type {Json | null} */ (null))
  let draft = $state(/** @type {Json | null} */ (null))
  let error = $state('')
  let msg = $state('')

  async function load() {
    try {
      page = await get('friends/' + id)
    } catch (e) {
      error = e.message
    }
  }
  load()

  function edit() {
    const f = page?.friend || {}
    draft = { name: f.name, phone: f.phone || '', email: f.email || '', note: f.note || '', channel: f.channel || '' }
  }

  /** @param {SubmitEvent} e */
  async function save(e) {
    e.preventDefault()
    error = ''
    try {
      await api('PATCH', 'friends/' + id, draft)
      draft = null
      msg = t('saved')
      await load()
    } catch (err) {
      error = err.message
    }
  }

  async function remove() {
    if (!confirm(t('fr_delete_q'))) return
    try {
      await del('friends/' + id)
      go('/loans')
    } catch (err) {
      error = err.message
    }
  }
</script>

{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if page}
  {const f = $derived(page.friend)}
  <p><a href="#/loans">← {t('nav_loans')}</a></p>
  <h1 class="h3">{f.name}</h1>
  {#if msg}<p class="text-success" role="status">{msg}</p>{/if}
  {#if draft}
    <form class="card card-body mb-3" onsubmit={save}>
      <div class="row g-2">
        <div class="col-md-6"><label class="form-label" for="f_name">{t('name')}</label><input id="f_name" class="form-control" bind:value={draft.name} required maxlength="120" /></div>
        <div class="col-md-3"><label class="form-label" for="f_phone">{t('ln_phone')}</label><input id="f_phone" class="form-control" type="tel" bind:value={draft.phone} maxlength="40" /></div>
        <div class="col-md-3"><label class="form-label" for="f_email">{t('ln_email')}</label><input id="f_email" class="form-control" type="email" bind:value={draft.email} maxlength="200" /></div>
        <div class="col-md-8"><label class="form-label" for="f_note">{t('fr_note')}</label><input id="f_note" class="form-control" bind:value={draft.note} maxlength="500" /></div>
        <div class="col-md-4"><label class="form-label" for="f_ch">{t('fr_channel')}</label>
          <select id="f_ch" class="form-select" bind:value={draft.channel}><option value="">{t('fr_ch_none')}</option><option value="sms">{t('fr_ch_sms')}</option><option value="email">{t('fr_ch_email')}</option></select></div>
        <div class="col-12 d-flex gap-2"><button class="btn btn-primary" type="submit">{t('save')}</button><button class="btn btn-outline-secondary" type="button" onclick={() => (draft = null)}>{t('cancel')}</button></div>
      </div>
    </form>
  {:else if !f.deleted}
    <dl class="row mb-2">
      {#if f.phone}<dt class="col-sm-2">{t('ln_phone')}</dt><dd class="col-sm-10">{f.phone}</dd>{/if}
      {#if f.email}<dt class="col-sm-2">{t('ln_email')}</dt><dd class="col-sm-10">{f.email}</dd>{/if}
      {#if f.channel}<dt class="col-sm-2">{t('fr_channel')}</dt><dd class="col-sm-10">{t('fr_ch_' + f.channel)}</dd>{/if}
      {#if f.note}<dt class="col-sm-2">{t('fr_note')}</dt><dd class="col-sm-10">{f.note}</dd>{/if}
    </dl>
    <div class="d-flex gap-2 mb-3">
      <button class="btn btn-outline-primary btn-sm" onclick={edit}>{t('edit')}</button>
      <button class="btn btn-outline-danger btn-sm" onclick={remove}>{t('delete')}</button>
    </div>
  {/if}
  {#each [['fr_has_from_us', page.has_from_us], ['fr_we_have', page.we_have], ['fr_history', page.history]] as [k, list]}
    {#if list.length}
      <h2 class="h5 mt-3">{t(k)}</h2>
      <ul class="list-group">
        {#each list as l (l.id)}<li class="list-group-item"><LoanRow loan={l} showFriend={false} onChange={load} /></li>{/each}
      </ul>
    {/if}
  {/each}
{/if}
