<script>
  // Loans (LEND-070): lent out, borrowed, returned, and the friends list.
  /** @import { Json } from '../lib/types.js' */
  import { get, post, qs } from '../lib/api.js'
  import { t } from '../lib/i18n.js'
  import { go } from '../lib/router.svelte.js'
  import LoanRow from '../lib/LoanRow.svelte'

  let tab = $state(sessionStorage.getItem('loans.tab') || 'out')
  let loans = $state(/** @type {Json[]} */ ([]))
  let friends = $state(/** @type {Json[]} */ ([]))
  let q = $state('')
  let newName = $state('')
  let busy = $state(false)
  let error = $state('')

  async function load() {
    busy = true
    error = ''
    try {
      if (tab === 'friends') friends = (await get('friends' + qs({ q }))).friends
      else loans = (await get('loans' + qs(tab === 'history' ? { state: 'returned' } : { direction: tab }))).loans
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }
  load()

  /** @param {string} k */
  function show(k) {
    tab = k
    sessionStorage.setItem('loans.tab', k)
    load()
  }

  /** @param {SubmitEvent} e */
  async function addFriend(e) {
    e.preventDefault()
    try {
      const f = await post('friends', { name: newName })
      go('/friend/' + f.id)
    } catch (err) {
      error = err.message
    }
  }
</script>

<h1 class="h3 mb-3">{t('nav_loans')}</h1>
<ul class="nav nav-tabs mb-3" role="tablist">
  {#each ['out', 'in', 'history', 'friends'] as k}
    <li class="nav-item" role="presentation">
      <button class={['nav-link', { active: tab === k }]} role="tab" aria-selected={tab === k} onclick={() => show(k)}>{t(k === 'out' ? 'ln_lent_out' : k === 'in' ? 'ln_borrowed' : k === 'history' ? 'ln_history' : 'ln_friends')}</button>
    </li>
  {/each}
</ul>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if busy}<p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>{/if}

{#if tab === 'friends'}
  <p class="text-body-secondary">{t('fr_help')}</p>
  <div class="row g-2 mb-3">
    <form class="col-md-6" role="search" onsubmit={(e) => { e.preventDefault(); load() }}>
      <label class="visually-hidden" for="fr_q">{t('search')}</label>
      <div class="input-group"><input id="fr_q" class="form-control" type="search" bind:value={q} oninput={load} placeholder={t('ln_friend_ph')} /><button class="btn btn-outline-primary" type="submit">{t('search')}</button></div>
    </form>
    <form class="col-md-6" onsubmit={addFriend}>
      <label class="visually-hidden" for="fr_new">{t('name')}</label>
      <div class="input-group"><input id="fr_new" class="form-control" type="text" bind:value={newName} placeholder={t('name')} required maxlength="120" /><button class="btn btn-primary" type="submit">{t('fr_add')}</button></div>
    </form>
  </div>
  {#if !busy && !friends.length}<p>{t('fr_none')}</p>{/if}
  <ul class="list-group">
    {#each friends as f (f.id)}
      <li class="list-group-item d-flex flex-wrap gap-2">
        <a class="me-auto" href={'#/friend/' + f.id}>{f.name}</a>
        {#if f.has_from_us}<span>{t('fr_has_from_us')}: {f.has_from_us}</span>{/if}
        {#if f.we_have}<span>{t('fr_we_have')}: {f.we_have}</span>{/if}
      </li>
    {/each}
  </ul>
{:else}
  {#if !busy && !loans.length}<p>{t(tab === 'out' ? 'ln_none_out' : tab === 'in' ? 'ln_none_in' : 'ln_none_history')}</p>{/if}
  <ul class="list-group">
    {#each loans as l (l.id)}
      <li class="list-group-item"><LoanRow loan={l} onChange={load} /></li>
    {/each}
  </ul>
{/if}
