// Every dialog in Studio acts once on a double-click (utils/doubleClick.ts).
import { guardDoubleClicks } from '~/utils/doubleClick'

export default defineNuxtPlugin(() => {
  guardDoubleClicks(document)
})
