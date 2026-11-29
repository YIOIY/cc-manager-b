import { t } from '../i18n'
import type { FeedbackKind, FeedbackStatus } from '../types/api'

export const feedbackKinds: { value: FeedbackKind; labelKey: string; hintKey: string }[] = [
  { value: 'problem', labelKey: 'feedback.kinds.problem.label', hintKey: 'feedback.kinds.problem.hint' },
  { value: 'suggestion', labelKey: 'feedback.kinds.suggestion.label', hintKey: 'feedback.kinds.suggestion.hint' },
  { value: 'other', labelKey: 'feedback.kinds.other.label', hintKey: 'feedback.kinds.other.hint' },
]

export const feedbackKindLabel = (kind: string) => {
  const row = feedbackKinds.find((k) => k.value === kind)
  return row ? t(row.labelKey) : kind
}

export const feedbackStatuses: {
  value: FeedbackStatus
  tone: 'warning' | 'primary' | 'success' | 'info'
}[] = [
  { value: 'open', tone: 'warning' },
  { value: 'in_progress', tone: 'primary' },
  { value: 'resolved', tone: 'success' },
  { value: 'closed', tone: 'info' },
]

export const feedbackStatusOf = (status: string) => {
  const meta = feedbackStatuses.find((s) => s.value === status)
  if (meta) {
    return {
      value: meta.value,
      label: t(`feedback.statuses.${meta.value}`),
      tone: meta.tone,
    }
  }
  return {
    value: status as FeedbackStatus,
    label: status,
    tone: 'info' as const,
  }
}
