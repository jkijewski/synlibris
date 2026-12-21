// Copy fields (CAT-080, CAT-120): only changed fields are sent; emptied ones are cleared.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'

vi.mock('./api.js', async (orig) => ({
  ...(await orig()),
  api: vi.fn(async () => ({ data: { id: 'i1' } })),
}))
vi.mock('./places.svelte.js', () => ({ places: { list: [] }, loadPlaces: vi.fn() }))
const { api } = await import('./api.js')
const { default: CopyEditor } = await import('./CopyEditor.svelte')

const copy = { id: 'c1', version: 4, condition: 'good', purchase_price: 39.9, current_value: null, notes: 'signed' }

describe('CopyEditor', () => {
  beforeEach(() => vi.mocked(api).mockClear())

  it('sends only what changed, with the copy version', async () => {
    const onSaved = vi.fn()
    render(CopyEditor, { copy, currency: 'PLN', onSaved, onCancel: () => {} })
    const user = userEvent.setup()
    await user.type(screen.getByLabelText(/Value/), '55,5')
    await user.clear(screen.getByLabelText(/Notes on this copy/))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(api).toHaveBeenCalledWith('PATCH', 'copies/c1', { clear: ['notes'], current_value: 55.5 }, { 'If-Match': '"v4"' })
    expect(onSaved).toHaveBeenCalledWith({ id: 'i1' })
  })

  it('refuses a value that is not a number', async () => {
    render(CopyEditor, { copy, currency: 'PLN', onSaved: () => {}, onCancel: () => {} })
    const user = userEvent.setup()
    await user.type(screen.getByLabelText(/Value/), 'a lot')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(api).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toContain('as a number')
  })
})
