import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ImdbLink } from './media'

const title = (...values: string[]) => ({ kind: 'movie' as const, title: 'Roads of Salt', external_ids: values.map((value) => ({ namespace: 'imdb', entity: 'movie', value })) })

afterEach(cleanup)

describe('ImdbLink', () => {
  it.each(['nm0000001', 'tt1/../../name/nm1', 'tt1?x=1#y', 'tt1\n', ' tt1', 'tt', ''])('has no link for %j', (value) => {
    render(<ImdbLink media={title(value)} />)
    expect(screen.queryByRole('link')).toBeNull()
  })

  it('takes the first number that is one', () => {
    render(<ImdbLink media={title('nm0000001', 'tt0000603', 'tt9')} />)
    const link = screen.getByRole('link', { name: 'Roads of Salt on IMDb (opens in a new tab)' })
    expect(link.getAttribute('href')).toBe('https://www.imdb.com/title/tt0000603')
  })
})
