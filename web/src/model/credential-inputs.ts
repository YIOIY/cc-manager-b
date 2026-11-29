import type { CredentialKey } from './account-form'
import { t } from '../i18n'

interface CredentialInput {
  key: CredentialKey
  label: string
  code: string
  placeholder: string
  required: boolean
  secret?: boolean
  textarea?: boolean
  wide?: boolean
  hint?: string
}

/** Credential form rows; labels follow the active locale. */
export function getCredentialInputs(): CredentialInput[] {
  return [
    {
      key: 'access_token',
      label: t('model.credentialInputs.access_token.label'),
      code: 'access_token',
      placeholder: t('model.credentialInputs.access_token.placeholder'),
      secret: true,
      required: true,
    },
    {
      key: 'refresh_token',
      label: t('model.credentialInputs.refresh_token.label'),
      code: 'refresh_token',
      placeholder: t('model.credentialInputs.refresh_token.placeholder'),
      secret: true,
      required: true,
    },
    {
      key: 'credential_email',
      label: t('model.credentialInputs.credential_email.label'),
      code: 'email',
      placeholder: t('model.credentialInputs.credential_email.placeholder'),
      required: true,
    },
    {
      key: 'account_uuid',
      label: t('model.credentialInputs.account_uuid.label'),
      code: 'account_uuid',
      placeholder: t('model.credentialInputs.account_uuid.placeholder'),
      required: true,
    },
    {
      key: 'organization_uuid',
      label: t('model.credentialInputs.organization_uuid.label'),
      code: 'organization_uuid',
      placeholder: t('model.credentialInputs.organization_uuid.placeholder'),
      required: true,
    },
    {
      key: 'organization_name',
      label: t('model.credentialInputs.organization_name.label'),
      code: 'organization_name',
      placeholder: t('model.credentialInputs.organization_name.placeholder'),
      required: true,
    },
    {
      key: 'last_refresh',
      label: t('model.credentialInputs.last_refresh.label'),
      code: 'last_refresh',
      placeholder: t('model.credentialInputs.last_refresh.placeholder'),
      required: true,
    },
    {
      key: 'expired',
      label: t('model.credentialInputs.expired.label'),
      code: 'expired',
      placeholder: t('model.credentialInputs.expired.placeholder'),
      required: true,
    },
    {
      key: 'credential_proxy_url',
      secret: true,
      label: t('model.credentialInputs.credential_proxy_url.label'),
      code: 'proxy_url',
      placeholder: t('model.credentialInputs.credential_proxy_url.placeholder'),
      required: true,
    },
    {
      key: 'verification_status',
      label: t('model.credentialInputs.verification_status.label'),
      code: 'verification_status',
      placeholder: t('model.credentialInputs.verification_status.placeholder'),
      required: true,
    },
    {
      key: 'credential_type',
      label: t('model.credentialInputs.credential_type.label'),
      code: 'type',
      placeholder: t('model.credentialInputs.credential_type.placeholder'),
      required: true,
    },
    {
      key: 'id_token',
      label: t('model.credentialInputs.id_token.label'),
      code: `id_token · ${t('model.credentialInputs.id_token.codeOptional')}`,
      placeholder: t('model.credentialInputs.id_token.placeholder'),
      secret: true,
      required: false,
    },
    {
      key: 'claude_device_ids_text',
      label: t('model.credentialInputs.claude_device_ids_text.label'),
      code: 'claude_device_ids',
      placeholder: t('model.credentialInputs.claude_device_ids_text.placeholder'),
      textarea: true,
      wide: true,
      required: false,
      hint: t('model.credentialInputs.claude_device_ids_text.hint'),
    },
  ]
}
