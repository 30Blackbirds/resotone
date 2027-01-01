import { useRoute } from 'nuxt/app'
import { attrs } from '../../../client/src/attrs.ts'
import { previewOf } from './address.ts'

/**
 * The attributes that tell Studio what an element shows: `v-bind` them on the element. A published
 * page gets none.
 */
export const resotoneAttrs: typeof attrs = (of) => (previewOf(useRoute().path) ? attrs(of) : {})
