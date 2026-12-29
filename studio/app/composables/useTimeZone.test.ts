// Whose clock a time is on, and what is said of it (US-R227).
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { resetNuxt, stubNuxt } from '~/test/nuxt'
import { cityOf, clockRange, ownZone } from '~/utils/zonedTime'

stubNuxt()
const project = ref({ id: 'p1' })
const timeZone = vi.fn(async () => 'Europe/Copenhagen')
vi.stubGlobal('useWorkspace', () => ({ project }))
vi.stubGlobal('useResonans', () => ({ timeZone }))
const { useTimeZone } = await import('./useTimeZone')
const days = { earliest: '2027-06-01' }

beforeEach(() => {
  resetNuxt()
  timeZone.mockReset().mockResolvedValue('Europe/Copenhagen')
})

it('is the project’s, and says so', async () => {
  const z = useTimeZone()
  await z.load()
  expect(z.zone.value).toBe('Europe/Copenhagen')
  expect(z.said.value).toEqual(['Copenhagen time', '(Europe/Copenhagen), as set for the project'])
  expect(z.range(days).min).toBe('2027-06-01T00:00')
  project.value = { id: 'p2' }
  expect(useTimeZone().setting.value).toBeNull()
  project.value = { id: 'p1' }
})

it('is the person’s own for a project with none; its days are then in UTC', async () => {
  timeZone.mockResolvedValue('')
  const z = useTimeZone()
  await z.load()
  expect(z.zone.value).toBe(ownZone())
  expect(z.said.value).toEqual([`Your own time zone: ${cityOf(ownZone())}`, `(${ownZone()}). The project has no time zone`])
  expect(z.range(days)).toEqual(clockRange(days, 'UTC', ownZone()))
})

it('is the person’s own, with no limits and no word of the project, while it is not known', async () => {
  timeZone.mockRejectedValue(new Error('offline'))
  const z = useTimeZone()
  await z.load()
  expect(z.said.value[1]).toBe(`(${ownZone()})`)
  expect(z.range(days)).toEqual({})
})

it('is the person’s own when the browser does not know the project’s, and says which that is', async () => {
  timeZone.mockResolvedValue('Mars/Olympus')
  const z = useTimeZone()
  await z.load()
  expect(z.zone.value).toBe(ownZone())
  expect(z.said.value[1]).toContain('does not know the time zone of the project, Mars/Olympus')
  expect(z.range(days)).toEqual({})
})
