import { computed } from 'vue'
import { useLocaleState } from '../i18n'
import * as zh from './content.zh'
import * as en from './content.en'

export type { HelpAreaKey, HelpBlock, HelpGroupKey, HelpTopic, SearchHit } from './types'

export { neighbours, richParts, searchHits, searchTopics, topicText } from './search'

export function useHelpContent() {
  const { locale } = useLocaleState()
  const pack = computed(() => (locale.value === 'en-US' ? en : zh))
  return {
    helpGroups: computed(() => pack.value.helpGroups),
    helpAreas: computed(() => pack.value.helpAreas),
    helpPath: computed(() => pack.value.helpPath),
    helpSuggestions: computed(() => pack.value.helpSuggestions),
    helpTopics: computed(() => pack.value.helpTopics),
  }
}
