import { addImports, addServerHandler, addServerTemplate, createResolver, defineNuxtModule, extendRouteRules } from 'nuxt/kit'

export type { Asset, Component, Link, Page, RichText } from '../../client/src/types.ts'

export interface ModuleOptions {
  /**
   * The content types the site shows, `['page']` when left out. Anybody can read the published
   * entries of these types in full, and of no others.
   */
  types?: string[]
}

export default defineNuxtModule<ModuleOptions>({
  meta: { name: '@resotone/nuxt', configKey: 'resotone', compatibility: { nuxt: '^4.0.0' } },
  setup({ types = ['page'] }, nuxt) {
    const { resolve } = createResolver(import.meta.url)
    nuxt.options.build.transpile.push(resolve('..', '..'))

    addImports([
      { name: 'useResotonePage', from: resolve('./runtime/page.js') },
      { name: 'resotoneAttrs', from: resolve('./runtime/attrs.js') },
    ])

    addServerTemplate({ filename: '#resotone/types', getContents: () => `export default ${JSON.stringify(types)}` })
    addServerHandler({ route: '/_resotone/page/:type/**', method: 'get', handler: resolve('./runtime/server/page.js') })
    addServerHandler({ route: '/_resotone/draft/:type/**', method: 'get', handler: resolve('./runtime/server/draft.js') })
    addServerHandler({ middleware: true, handler: resolve('./runtime/server/headers.js') })

    // A site may keep all its pages in a cache. A draft is never one of them.
    for (const route of ['/preview/**', '/_resotone/draft/**']) {
      extendRouteRules(route, { cache: false, isr: false }, { override: true })
    }
  },
})
