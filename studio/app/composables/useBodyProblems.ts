// The rules the values on screen break, under each field while it is typed
// (US-R113). The API has the rules and is asked; nothing here knows one. Not
// being able to ask says nothing: Publish asks again.
import { debounce } from '@grundtone/utils'
import { FIELD_PROBLEMS, type FieldProblem } from '~/utils/fieldProblems'

interface Source {
  /** The type of the document on screen; '' for none. */
  type: () => string
  body: () => Record<string, unknown>
  canEdit: () => boolean
}

export function useBodyProblems({ type, body, canEdit }: Source) {
  const { bodyProblems } = useResonans()
  const problems = shallowRef<FieldProblem[]>([])
  provide(FIELD_PROBLEMS, problems)

  let asked = 0
  const ask = debounce(async () => {
    const mine = ++asked
    const found = await bodyProblems(type(), body()).catch(() => [])
    // Not over what was asked later.
    if (mine === asked) problems.value = found.map((p) => ({ ...p, path: (p.path ?? '').replace(/\[(\d+)\]/g, '.$1') }))
  }, 300)
  watch(
    [type, body],
    ([now], [before]) => {
      if (now !== before) problems.value = []
      if (now && canEdit()) ask()
    },
    { immediate: true },
  )
  onBeforeUnmount(() => {
    asked++
    ask.cancel()
  })
}
