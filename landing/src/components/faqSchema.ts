import type { Dict } from '../i18n'

/** FAQPage structured data built from the page's own questions. */
export function faqSchema(t: Dict) {
  return {
    '@context': 'https://schema.org',
    '@type': 'FAQPage',
    inLanguage: t.htmlLang,
    mainEntity: t.faq.items.map((item) => ({
      '@type': 'Question',
      name: item.q,
      acceptedAnswer: { '@type': 'Answer', text: item.a },
    })),
  }
}
