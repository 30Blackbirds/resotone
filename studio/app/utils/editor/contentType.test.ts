import { expect, it } from 'vitest'
import { typeIcon } from './contentType'

it('has an icon for each content type, a page for one it does not know (US-R110 AC-1)', () => {
  expect(['page', 'release', 'tour_date', 'pressArticle', 'artist', 'x'].map(typeIcon)).toEqual(['file', 'music', 'calendar', 'file-text', 'user', 'file'])
})
