<script>
  // Settings → Export and data (EXP-010..050, EXP-120..150): download the
  // whole library, import a SynLibris export into an empty library, clear
  // all data. Web UI only: the phone app has no export.
  /** @import { Json } from './types.js' */
  import { post, download } from './api.js'
  import { t, fmtDate } from './i18n.js'

  const formats = ['json', 'xlsx', 'csv', 'goodreads', 'storygraph', 'mylibrary', 'mylibrary-pl', 'libib']
  let format = $state('json')
  let withKeys = $state(false)
  let keysUnderstood = $state(false)
  let busy = $state('')
  let error = $state('')
  let msg = $state('')

  let file = $state(/** @type {File | null} */ (null))
  let check = $state(/** @type {Json | null} */ (null))

  let confirmWord = $state('')
  let cleared = $state(/** @type {Json | null} */ (null))

  /** @param {string} what @param {() => Promise<void>} fn */
  async function run(what, fn) {
    error = ''
    msg = ''
    busy = what
    try {
      await fn()
    } catch (e) {
      error = e.message
    } finally {
      busy = ''
    }
  }

  const exportNow = () =>
    run('export', async () => {
      const name = await download('export', { format, api_keys: format === 'json' && withKeys })
      msg = t('ex_saved') + ' ' + name
    })

  /** @param {Event} e */
  function pick(e) {
    const input = /** @type {HTMLInputElement} */ (e.target)
    file = input.files?.[0] || null
    check = null
    cleared = null
    if (!file) return
    const f = file
    run('check', async () => {
      check = await post('export/import?dry_run=1', f, { 'Content-Type': 'application/octet-stream' })
    })
  }

  const importNow = () =>
    run('import', async () => {
      if (!file) return
      check = await post('export/import', file, { 'Content-Type': 'application/octet-stream' })
      msg = t('ex_imported')
    })

  const clearNow = () =>
    run('clear', async () => {
      cleared = await post('library/clear', { confirm: confirmWord })
      confirmWord = ''
      check = null
      msg = t('ex_cleared')
    })

  /** @param {Json} c */
  function summary(c) {
    const parts = [`${c.items} ${t('ex_n_items')}`, `${c.copies} ${t('ex_n_copies')}`, `${c.friends} ${t('ex_n_friends')}`, `${c.loans} ${t('ex_n_loans')}`, `${c.wishes} ${t('ex_n_wishes')}`, `${c.changes} ${t('ex_n_changes')}`]
    if (c.deleted_items) parts.push(`${c.deleted_items} ${t('ex_n_deleted')}`)
    return parts.join(', ')
  }
</script>

{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if msg}<div class="alert alert-success" role="status">{msg}</div>{/if}

<section class="card card-body mb-3" aria-labelledby="ex_h">
  <h2 class="h5" id="ex_h">{t('ex_title')}</h2>
  <p class="small">{t('ex_help')}</p>
  <fieldset class="mb-3">
    <legend class="form-label fs-6">{t('ex_format')}</legend>
    {#each formats as f}
      <div class="form-check">
        <input class="form-check-input" type="radio" name="ex_format" id={'ex_' + f} value={f} bind:group={format} />
        <label class="form-check-label" for={'ex_' + f}><strong>{t('ex_f_' + f)}</strong> <span class="text-body-secondary small">{t('ex_d_' + f)}</span></label>
      </div>
    {/each}
  </fieldset>
  {#if format === 'json'}
    <div class="form-check mb-2">
      <input class="form-check-input" type="checkbox" id="ex_keys" bind:checked={withKeys} onchange={() => (keysUnderstood = false)} />
      <label class="form-check-label" for="ex_keys">{t('ex_keys')}</label>
    </div>
    {#if withKeys}
      <div class="alert alert-danger py-2" role="alert">
        <p class="mb-2"><strong>{t('ex_keys_warn_h')}</strong> {t('ex_keys_warn')}</p>
        <div class="form-check mb-0">
          <input class="form-check-input" type="checkbox" id="ex_keys_ok" bind:checked={keysUnderstood} />
          <label class="form-check-label" for="ex_keys_ok">{t('ex_keys_ok')}</label>
        </div>
      </div>
    {/if}
  {/if}
  <div>
    <button class="btn btn-primary" type="button" onclick={exportNow} disabled={!!busy || (format === 'json' && withKeys && !keysUnderstood)}>
      {#if busy === 'export'}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{t('ex_download')}
    </button>
  </div>
</section>

<section class="card card-body mb-3" aria-labelledby="im_h">
  <h2 class="h5" id="im_h">{t('ex_import_title')}</h2>
  <p class="small">{t('ex_import_help')}</p>
  <label class="form-label" for="im_file">{t('ex_import_file')}</label>
  <input id="im_file" class="form-control mb-2" type="file" accept=".zip,.json,application/zip,application/json" onchange={pick} disabled={!!busy} />
  {#if busy === 'check' || busy === 'import'}<p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>{/if}
  {#if check}
    <p class="mb-2">
      {check.imported ? t('ex_import_done') : t('ex_import_holds')} {summary(check.contents)}.
      {#if check.exported_at}<span class="text-body-secondary small">{t('ex_exported_at')} {fmtDate(check.exported_at)}{#if check.app_version}, SynLibris {check.app_version}{/if}.</span>{/if}
      {#if check.contents.api_keys}<br /><span class="small">{t('ex_import_keys')}</span>{/if}
    </p>
    {#if !check.imported}
      {#if check.library_empty}
        <div><button class="btn btn-primary" type="button" onclick={importNow} disabled={!!busy}>{t('ex_import_go')}</button></div>
      {:else}
        <div class="alert alert-warning py-2 mb-0" role="alert">{t('ex_import_not_empty')}</div>
      {/if}
    {/if}
  {/if}
</section>

<section class="card card-body border-danger mb-3" aria-labelledby="cl_h">
  <h2 class="h5 text-danger" id="cl_h">{t('ex_clear_title')}</h2>
  <p class="small mb-1">{t('ex_clear_help')}</p>
  <p class="small">{t('ex_clear_keeps')}</p>
  <form class="row g-2 align-items-end" onsubmit={(e) => { e.preventDefault(); if (confirmWord === 'DELETE') clearNow() }}>
    <div class="col-sm-6 col-md-4">
      <label class="form-label" for="cl_word">{t('ex_clear_type')}</label>
      <input class="form-control" id="cl_word" autocomplete="off" spellcheck="false" bind:value={confirmWord} />
    </div>
    <div class="col-auto">
      <button class="btn btn-danger" type="submit" disabled={confirmWord !== 'DELETE' || !!busy}>
        {#if busy === 'clear'}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{t('ex_clear_go')}
      </button>
    </div>
  </form>
  {#if cleared}
    <p class="small mt-2 mb-0" role="status">{t('ex_cleared_detail')} {summary(cleared.contents)}. {t('ex_cleared_copy')} <code>backups/{cleared.backup}</code></p>
  {/if}
</section>
