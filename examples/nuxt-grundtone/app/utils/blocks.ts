import type { Asset, Component, RichText } from '@resotone/nuxt'

// The blocks this site draws, with the fields they have in Resotone. An empty field is left out.

interface Block<Name extends string> extends Component {
  _type: Name
}
export interface HeroBlock extends Block<'hero'> {
  eyebrow?: string
  heading: string
  subheading?: string
  image?: Asset
  ctaLabel?: string
  ctaHref?: string
  secondaryCtaLabel?: string
  secondaryCtaHref?: string
}
export interface TextBlock extends Block<'rich_text'> {
  value?: RichText
}
export interface ImageBlock extends Block<'image'> {
  asset?: Asset
  caption?: string
}
export interface SectionBlock extends Block<'section_header'> {
  anchor?: string
  eyebrow?: string
  heading: string
  lead?: string
}
export interface CardsBlock extends Block<'feature_grid'> {
  features?: { title: string; body?: string; icon?: string }[]
}
export interface QuestionsBlock extends Block<'faq'> {
  heading?: string
  questions?: { question: string; answer: string }[]
}
export interface ActionBlock extends Block<'cta'> {
  heading?: string
  label: string
  href: string
}

/** What each block gets: its content, and where that is in the page, such as `components.2`. */
export interface BlockProps<B extends Component> {
  block: B
  path: string
}
