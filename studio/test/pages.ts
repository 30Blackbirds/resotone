// Documents as the page tree gives them, named from the shared fake data.
import type { TreeItem } from '../app/utils/editor/types'
import { album } from './fake'
import { slug } from './media'

export const pageId = (i: number) => `00000000-0000-4000-8000-${String(i).padStart(12, '0')}`

export const treePage = (i: number, over: Partial<TreeItem> = {}): TreeItem => ({
  id: pageId(i),
  type: 'page',
  title: album(i).title,
  slug: slug(album(i).title),
  status: 'published',
  updatedAt: '',
  ...over,
})
