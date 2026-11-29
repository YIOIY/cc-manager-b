export type HelpGroupKey = 'manual' | 'faq'

export type HelpBlock =
  | { type: 'p'; text: string }
  | { type: 'steps'; items: string[] }
  | { type: 'list'; items: string[] }
  | { type: 'note'; tone: 'info' | 'warn'; text: string }
  | { type: 'code'; label?: string; text: string }
  | { type: 'link'; text: string; topic: string }
  /** A short sequence shown as connected stages. */
  | { type: 'flow'; steps: { title: string; text: string }[] }
  | { type: 'table'; head: string[]; rows: string[][] }

export type HelpAreaKey = 'onboard' | 'connection' | 'money' | 'account'

export interface HelpTopic {
  id: string
  group: HelpGroupKey
  title: string
  /** One line saying what the topic answers; shown on cards and under the title. */
  summary: string
  /** Icon name for manual topics (mapped to a component in the view). */
  icon?: string
  /** Which group of questions an FAQ topic belongs to. */
  area?: HelpAreaKey
  /** Extra words people search for that the text itself may not contain. */
  keywords?: string[]
  blocks: HelpBlock[]
}

export interface SearchHit {
  topic: HelpTopic
  /** Text around the first match in the body; `match` is empty when only the title or a keyword matched. */
  before: string
  match: string
  after: string
}
