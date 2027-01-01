// A package as npm would hold it, and a site made of the examples in its guides.
import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { REPO } from './server.ts'

/** The version of pnpm that installs a site. */
export const { packageManager } = JSON.parse(readFileSync(join(REPO, 'packages/package.json'), 'utf8')) as { packageManager: string }

/** Builds the package `packages/<name>` and packs it into `dir`. */
export function pack(name: string, dir: string): { file: string; files: string[] } {
  const cwd = join(REPO, 'packages', name)
  execFileSync('pnpm', ['build'], { cwd, stdio: 'pipe' })
  const { filename } = JSON.parse(execFileSync('pnpm', ['pack', '--json', '--pack-destination', dir], { cwd, encoding: 'utf8' })) as { filename: string }
  return { file: filename, files: execFileSync('tar', ['-tzf', filename], { encoding: 'utf8' }).trim().split('\n').sort() }
}

/** Writes the examples of the guides into `site`. The first line of each names its file, in a comment. */
export function writeExamples(site: string, ...guides: string[]): string[] {
  return guides.flatMap((guide) =>
    [...readFileSync(join(REPO, guide), 'utf8').matchAll(/```(?:ts|vue)\n(?:\/\/|<!--) (\S+)(?: -->)?\n(.*?)```/gs)].map(([, name, code]) => {
      mkdirSync(dirname(join(site, name!)), { recursive: true })
      writeFileSync(join(site, name!), code!)
      return name!
    }),
  )
}
