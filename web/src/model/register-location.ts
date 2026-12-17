/** Platform-accepted registration regions (ISO-like codes). US may omit a custom proxy. */
export const REGISTER_LOCATIONS = [
  'US',
  'VN',
  'SG',
  'GB',
  'MY',
  'DE',
  'ID',
  'HK',
  'ZA',
  'PH',
  'CA',
  'KR',
  'FR',
  'JP',
  'TW',
  'PT',
  'AU',
  'IT',
  'NL',
  'BR',
  'NZ',
  'PK',
  'IN',
  'ES',
  'DK',
  'NP',
  'IL',
  'EG',
  'FI',
  'AE',
  'PE',
  'KH',
  'KE',
  'GE',
  'TH',
  'MX',
  'LT',
  'IE',
  'NG',
  'TR',
  'AT',
  'CH',
  'SE',
  'RU',
  'AR',
] as const

export type RegisterLocation = (typeof REGISTER_LOCATIONS)[number]

export function isSupportedRegisterLocation(code: string | null | undefined): code is RegisterLocation {
  return !!code && (REGISTER_LOCATIONS as readonly string[]).includes(code)
}

/** Only US can rely on the platform's automatic proxy assignment. */
export function registerLocationNeedsCustomProxy(code: string | null | undefined): boolean {
  return !!code && code !== 'US'
}
