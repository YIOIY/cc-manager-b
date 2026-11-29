import type { HelpBlock, HelpTopic, SearchHit } from './types'

function blockTexts(block: HelpBlock): string[] {
  switch (block.type) {
    case 'steps':
    case 'list':
      return block.items
    case 'code':
      return [block.label || '', block.text]
    case 'flow':
      return block.steps.flatMap((step) => [step.title, step.text])
    case 'table':
      return [...block.head, ...block.rows.flat()]
    default:
      return [block.text]
  }
}

/** All searchable text of a topic. */
export function topicText(topic: HelpTopic): string {
  return [topic.title, topic.summary, ...(topic.keywords || []), ...topic.blocks.flatMap(blockTexts)].join('\n')
}

/** Topics whose title, keywords or text contain the query (case-insensitive). */
export function searchTopics(topics: HelpTopic[], query: string): HelpTopic[] {
  const q = query.trim().toLowerCase()
  if (!q) return topics
  return topics.filter((t) => topicText(t).toLowerCase().includes(q))
}

const HIT_BEFORE = 28
const HIT_AFTER = 40

/** Matching topics with the text around the first match, for a results list. */
export function searchHits(topics: HelpTopic[], query: string): SearchHit[] {
  const q = query.trim().toLowerCase()
  if (!q) return []
  return searchTopics(topics, q).map((topic) => {
    for (const text of [topic.summary, ...topic.blocks.flatMap(blockTexts)]) {
      const at = text.toLowerCase().indexOf(q)
      if (at < 0) continue
      const start = Math.max(0, at - HIT_BEFORE)
      const end = Math.min(text.length, at + q.length + HIT_AFTER)
      return {
        topic,
        before: (start > 0 ? '…' : '') + text.slice(start, at),
        match: text.slice(at, at + q.length),
        after: text.slice(at + q.length, end) + (end < text.length ? '…' : ''),
      }
    }
    return { topic, before: topic.summary, match: '', after: '' }
  })
}

/** Splits text on 「…」 so the names of buttons and fields can be set apart. */
export function richParts(text: string): { text: string; ui: boolean }[] {
  const parts: { text: string; ui: boolean }[] = []
  let last = 0
  for (const m of text.matchAll(/「([^「」]+)」/g)) {
    if (m.index != null && m.index > last) parts.push({ text: text.slice(last, m.index), ui: false })
    parts.push({ text: m[1]!, ui: true })
    last = (m.index ?? 0) + m[0].length
  }
  if (last < text.length) parts.push({ text: text.slice(last), ui: false })
  return parts
}

/** The topics before and after `id` in reading order. */
export function neighbours(id: string, topics: HelpTopic[]): { previous: HelpTopic | null; next: HelpTopic | null } {
  const at = topics.findIndex((t) => t.id === id)
  if (at < 0) return { previous: null, next: null }
  return { previous: topics[at - 1] ?? null, next: topics[at + 1] ?? null }
}
