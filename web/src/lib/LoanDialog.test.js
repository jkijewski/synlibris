// Lend dialog (LEND-030): a friend and a return date, or a clear message.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'

vi.mock('./api.js', async (orig) => ({
  ...(await orig()),
  get: vi.fn(async (path) => (path === 'loans/defaults' ? { default_period: '2w' } : { friends: [{ id: 'f1', name: 'Anna' }] })),
  post: vi.fn(async (_path, body) => ({ id: 'l1', ...body })),
}))
const { post } = await import('./api.js')
const { default: LoanDialog } = await import('./LoanDialog.svelte')

describe('LoanDialog', () => {
  beforeEach(() => vi.mocked(post).mockClear())

  it('lends to an existing friend with the family default period', async () => {
    const onDone = vi.fn()
    render(LoanDialog, { itemId: 'i1', direction: 'out', onDone, onCancel: () => {} })
    const user = userEvent.setup()
    await user.click(await screen.findByLabelText('Anna'))
    await user.click(screen.getByRole('button', { name: 'Lend' }))
    expect(post).toHaveBeenCalledWith('loans', { direction: 'out', due: '2w', note: '', item_id: 'i1', friend_id: 'f1' })
    expect(onDone).toHaveBeenCalled()
  })

  it('adds a new friend by name and lends a single copy', async () => {
    render(LoanDialog, { itemId: 'i1', copyId: 'c7', direction: 'out', onDone: () => {}, onCancel: () => {} })
    const user = userEvent.setup()
    await user.type(screen.getByPlaceholderText('Type a name…'), 'Bartek')
    await user.click(screen.getByLabelText(/New friend/))
    await user.click(screen.getByLabelText('No date'))
    await user.click(screen.getByRole('button', { name: 'Lend' }))
    expect(post).toHaveBeenCalledWith('loans', { direction: 'out', due: 'none', note: '', copy_id: 'c7', friend: { name: 'Bartek' } })
  })

  it('asks for a friend instead of sending', async () => {
    render(LoanDialog, { itemId: 'i1', direction: 'in', onDone: () => {}, onCancel: () => {} })
    await userEvent.setup().click(screen.getByRole('button', { name: 'Save' }))
    expect(post).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toBe('Friend?')
  })
})
