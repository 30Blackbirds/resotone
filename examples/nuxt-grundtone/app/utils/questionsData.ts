import type { Component } from '@resotone/nuxt'
import type { QuestionsBlock } from './blocks'

/**
 * The questions and answers of a page as schema.org data, for search engines: the content of a
 * `<script type="application/ld+json">`. Undefined when the page has none.
 */
export function questionsData(components: Component[]): string | undefined {
  const questions = components.filter((c): c is QuestionsBlock => c._type === 'faq').flatMap((block) => block.questions ?? [])
  if (!questions.length) return undefined
  const data = {
    '@context': 'https://schema.org',
    '@type': 'FAQPage',
    mainEntity: questions.map(({ question, answer }) => ({
      '@type': 'Question',
      name: question,
      acceptedAnswer: { '@type': 'Answer', text: answer },
    })),
  }
  // In a script "</script>" would end it, also inside a text.
  return JSON.stringify(data).replaceAll('<', '\\u003c')
}
