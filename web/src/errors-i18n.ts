import {
  ErrorMessages,
  ErrorMessagesEn,
  ErrorHints,
  ErrorHintsEn,
  FieldLabels,
  FieldLabelsEn,
  type ErrorCode,
} from './generated/error-codes'
import { getLocale } from './i18n'

export function localizedErrorMessage(code: string): string | undefined {
  const key = code as ErrorCode
  const table = getLocale() === 'en-US' ? ErrorMessagesEn : ErrorMessages
  return table[key]
}

export function localizedErrorHint(code: string): string | undefined {
  const key = code as ErrorCode
  const table = getLocale() === 'en-US' ? ErrorHintsEn : ErrorHints
  return table[key]
}

export function localizedFieldLabel(field: string): string {
  const table = getLocale() === 'en-US' ? FieldLabelsEn : FieldLabels
  return table[field] || field
}
