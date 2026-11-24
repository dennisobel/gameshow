// A question is written for Global (everyone) or for one country. The server stores
// "global" or an upper-case ISO 3166-1 alpha-2 code, and knows nothing else about
// regions: the names, and the list an editor picks from, live here.

export const GLOBAL = 'global'

// Every officially assigned alpha-2 code. Names come from the browser (Intl), so no
// translation table is shipped and the names follow whatever the editor's browser knows.
// scripts/check-regions.mjs holds this list to 249 codes that all resolve to a name.
export const COUNTRY_CODES = [
  'AD','AE','AF','AG','AI','AL','AM','AO','AQ','AR','AS','AT','AU','AW','AX','AZ',
  'BA','BB','BD','BE','BF','BG','BH','BI','BJ','BL','BM','BN','BO','BQ','BR','BS','BT','BV','BW','BY','BZ',
  'CA','CC','CD','CF','CG','CH','CI','CK','CL','CM','CN','CO','CR','CU','CV','CW','CX','CY','CZ',
  'DE','DJ','DK','DM','DO','DZ',
  'EC','EE','EG','EH','ER','ES','ET',
  'FI','FJ','FK','FM','FO','FR',
  'GA','GB','GD','GE','GF','GG','GH','GI','GL','GM','GN','GP','GQ','GR','GS','GT','GU','GW','GY',
  'HK','HM','HN','HR','HT','HU',
  'ID','IE','IL','IM','IN','IO','IQ','IR','IS','IT',
  'JE','JM','JO','JP',
  'KE','KG','KH','KI','KM','KN','KP','KR','KW','KY','KZ',
  'LA','LB','LC','LI','LK','LR','LS','LT','LU','LV','LY',
  'MA','MC','MD','ME','MF','MG','MH','MK','ML','MM','MN','MO','MP','MQ','MR','MS','MT','MU','MV','MW','MX','MY','MZ',
  'NA','NC','NE','NF','NG','NI','NL','NO','NP','NR','NU','NZ',
  'OM',
  'PA','PE','PF','PG','PH','PK','PL','PM','PN','PR','PS','PT','PW','PY',
  'QA',
  'RE','RO','RS','RU','RW',
  'SA','SB','SC','SD','SE','SG','SH','SI','SJ','SK','SL','SM','SN','SO','SR','SS','ST','SV','SX','SY','SZ',
  'TC','TD','TF','TG','TH','TJ','TK','TL','TM','TN','TO','TR','TT','TV','TW','TZ',
  'UA','UG','UM','US','UY','UZ',
  'VA','VC','VE','VG','VI','VN','VU',
  'WF','WS',
  'YE','YT',
  'ZA','ZM','ZW',
] as const

let names: Intl.DisplayNames | null = null
function displayNames(): Intl.DisplayNames | null {
  if (names) return names
  try {
    names = new Intl.DisplayNames(['en'], { type: 'region', fallback: 'none' })
  } catch {
    names = null
  }
  return names
}

/** "Kenya" for "KE", "Everyone" for global. An unknown code is shown as it is. */
export function regionName(code: string): string {
  if (code === GLOBAL) return 'Global'
  return displayNames()?.of(code) ?? code
}

/** What to call the region when there is room: "Global (everyone)". */
export function regionLabel(code: string): string {
  return code === GLOBAL ? 'Global (everyone)' : `${regionName(code)} (${code})`
}

export interface RegionOption {
  code: string
  label: string
}

/** Every country, A to Z by name. */
export function allCountries(): RegionOption[] {
  return COUNTRY_CODES.map((code) => ({ code, label: regionName(code) })).sort((a, b) => a.label.localeCompare(b.label, 'en'))
}
