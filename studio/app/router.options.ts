import type { RouterConfig } from '@nuxt/schema'
import { FORMER_ADDRESSES } from './utils/settingsPages'

export default <RouterConfig>{ routes: (pages) => [...pages, ...FORMER_ADDRESSES] }
