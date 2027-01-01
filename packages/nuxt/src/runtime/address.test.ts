import { describe, expect, it } from 'vitest'
import { first, movedTo, pathOf, previewOf, slugOf } from './address.ts'

describe('slugOf', () => {
  it.each([
    ['/live', 'live'],
    ['/releases//inside/', 'releases/inside'],
    [['releases', 'inside'], 'releases/inside'],
    ['/', ''],
    ['/bl%C3%A5', 'blå'],
    ['/releases%2Finside', 'releases/inside'],
    ['/%E0%A4%A', '%E0%A4%A'],
  ])('reads %j as %j', (address, slug) => expect(slugOf(address)).toBe(slug))
})

it('pathOf writes a slug so that nothing in it is more than a letter', () => {
  expect(pathOf('releases/blå?#\\')).toBe('releases/bl%C3%A5%3F%23%5C')
})

describe('previewOf', () => {
  it('reads the type and the slug', () => {
    expect(previewOf('/preview/page/releases/inside')).toEqual({ type: 'page', slug: 'releases/inside' })
    expect(previewOf(['preview', 'post', 'live'])).toEqual({ type: 'post', slug: 'live' })
  })
  it.each(['/', '/live', '/preview', '/preview/page', '/previews/page/live', '/da/preview/page/live'])('is nothing for %s', (address) => expect(previewOf(address)).toBeUndefined())
})

describe('movedTo', () => {
  it.each([
    ['/old', 'old', 'new', '/new'],
    ['/old/', 'old', 'releases/new', '/releases/new'],
    ['/blog/old', 'old', 'new', '/blog/new'],
    ['/releases/old', 'releases/old', 'old', '/old'],
    ['/gammel-bl%C3%A5', 'gammel-blå', 'ny-blå', '/ny-bl%C3%A5'],
    ['//other.example/old', 'old', 'new', '/other.example/new'],
    ['/%2Fother.example/old', 'old', 'new', '/other.example/new'],
  ])('sends %s on', (address, asked, slug, target) => expect(movedTo(address, asked, slug)).toBe(target))

  it.each([
    ['/live', 'live', 'live'],
    ['/', 'home', 'start'], // the site's own address for it
    ['/very-old', 'old', 'new'],
  ])('leaves %s where it is', (address, asked, slug) => expect(movedTo(address, asked, slug)).toBeUndefined())
})

it('first takes one text of a query', () => {
  expect([first('a'), first(['a', 'b']), first([null, 'b']), first(undefined), first(null)]).toEqual(['a', 'a', 'b', undefined, undefined])
})
