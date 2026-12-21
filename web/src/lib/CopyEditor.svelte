<script>
  // One copy's own fields (CAT-080, CAT-120): place, condition, purchase
  // price and date, current value and notes. All optional; an emptied field
  // is cleared. Never asked while scanning.
  /** @import { Json } from './types.js' */
  import { api } from './api.js'
  import { t, CONDITIONS } from './i18n.js'
  import { places, loadPlaces } from './places.svelte.js'

  /** @type {{ copy: Json, currency: string, onSaved: (item: Json) => void, onCancel: () => void }} */
  let { copy, currency, onSaved, onCancel } = $props()
  const id = (/** @type {string} */ k) => 'ce_' + k + '_' + copy.id
  /** @param {any} v */
  const str = (v) => (v === null || v === undefined ? '' : String(v))
  // the form starts from the copy as it was when opened
  const initial = () => ({
    location: str(copy.location), condition: str(copy.condition), purchase_date: str(copy.purchase_date),
    purchase_price: str(copy.purchase_price), current_value: str(copy.current_value), notes: str(copy.notes),
  })
  let f = $state(initial())
  let busy = $state(false)
  let error = $state('')

  /** @param {SubmitEvent} e */
  async function save(e) {
    e.preventDefault()
    busy = true
    error = ''
    /** @type {Json} */
    const body = { clear: [] }
    for (const k of ['location', 'condition', 'purchase_date', 'notes']) {
      const v = f[/** @type {keyof typeof f} */ (k)].trim()
      if (v === str(copy[k])) continue
      if (k === 'location') body.location = v
      else if (v) body[k] = v
      else body.clear.push(k)
    }
    for (const k of ['purchase_price', 'current_value']) {
      const raw = f[/** @type {keyof typeof f} */ (k)].trim().replace(',', '.')
      if (raw === str(copy[k])) continue
      if (raw === '') body.clear.push(k)
      else if (isNaN(Number(raw)) || Number(raw) < 0) { error = t('ce_bad_number'); busy = false; return }
      else body[k] = Number(raw)
    }
    try {
      const r = await api('PATCH', 'copies/' + copy.id, body, { 'If-Match': '"v' + copy.version + '"' })
      if (body.location !== undefined) loadPlaces()
      onSaved(r.data)
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<form class="copyedit row g-2 align-items-end w-100" onsubmit={save}>
  {#if places.list.length}
    <div class="col-12 col-sm-6 col-lg-3">
      <label class="form-label small mb-1" for={id('loc')}>{t('location')}</label>
      <input class="form-control form-control-sm" id={id('loc')} list={id('locs')} bind:value={f.location} maxlength="80" autocomplete="off" />
      <datalist id={id('locs')}>{#each places.list as p}<option value={p.name}></option>{/each}</datalist>
    </div>
  {/if}
  <div class="col-6 col-sm-3 col-lg-2">
    <label class="form-label small mb-1" for={id('cond')}>{t('condition')}</label>
    <select class="form-select form-select-sm" id={id('cond')} bind:value={f.condition}>
      <option value="">—</option>{#each CONDITIONS as k}<option value={k}>{t('cond_' + k)}</option>{/each}
    </select>
  </div>
  <div class="col-6 col-sm-3 col-lg-2">
    <label class="form-label small mb-1" for={id('pp')}>{t('purchase_price')} ({currency})</label>
    <input class="form-control form-control-sm" id={id('pp')} inputmode="decimal" bind:value={f.purchase_price} />
  </div>
  <div class="col-6 col-sm-3 col-lg-2">
    <label class="form-label small mb-1" for={id('pd')}>{t('purchase_date')}</label>
    <input class="form-control form-control-sm" id={id('pd')} placeholder="YYYY-MM-DD" bind:value={f.purchase_date} aria-describedby={id('pdh')} />
    <span class="visually-hidden" id={id('pdh')}>{t('purchase_date_help')}</span>
  </div>
  <div class="col-6 col-sm-3 col-lg-2">
    <label class="form-label small mb-1" for={id('cv')}>{t('current_value')} ({currency})</label>
    <input class="form-control form-control-sm" id={id('cv')} inputmode="decimal" bind:value={f.current_value} />
  </div>
  <div class="col-12">
    <label class="form-label small mb-1" for={id('notes')}>{t('copy_notes')}</label>
    <input class="form-control form-control-sm" id={id('notes')} bind:value={f.notes} maxlength="5000" />
  </div>
  {#if error}<div class="col-12"><div class="alert alert-danger py-1 mb-0" role="alert">{error}</div></div>{/if}
  <div class="col-12 d-flex gap-2">
    <button class="btn btn-primary btn-sm" type="submit" disabled={busy}>{t('save')}</button>
    <button class="btn btn-outline-secondary btn-sm" type="button" onclick={onCancel}>{t('cancel')}</button>
  </div>
</form>
