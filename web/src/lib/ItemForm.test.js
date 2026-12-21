// Details fields kept in item.extra (CAT-010, LKP-040).
import { describe, it, expect } from 'vitest'
import { cleanExtra, extraFromRecord } from './ItemForm.svelte'

describe('cleanExtra', () => {
  it('turns typed text into lists and drops empty fields', () => {
    const out = cleanExtra({ genres: 'Fantasy, ,Sci-fi ', contents: 'One\n\nTwo', place: '  ', dimensions: ' 24 cm ', tracks: [{ title: '' }] })
    expect(out).toEqual({ genres: ['Fantasy', 'Sci-fi'], contents: ['One', 'Two'], dimensions: '24 cm' })
  })

  it('keeps tracks with a title and numbers their discs', () => {
    const out = cleanExtra({ tracks: [{ title: ' Intro ', disc: '', position: 'A1' }, { title: '' }] })
    expect(out.tracks).toEqual([{ disc: 1, position: 'A1', title: 'Intro' }])
  })
})

describe('extraFromRecord', () => {
  it('copies the details the NAS prepared', () => {
    const details = { genres: ['Poetry'] }
    const x = extraFromRecord({ details })
    expect(x).toEqual(details)
    expect(x).not.toBe(details)
  })

  it('falls back to the record fields', () => {
    expect(extraFromRecord({ binding: 'hardback', genres: [], title: 'x' })).toEqual({ binding: 'hardback' })
  })
})
