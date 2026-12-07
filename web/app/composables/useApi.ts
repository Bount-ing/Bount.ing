// Fetch from the Go API: the internal address while rendering on the server
// (forwarding the visitor's session cookie), same-origin /api in the browser.
export function useApi<T>(path: string | (() => string), opts: { key?: string, query?: any } = {}) {
  const config = useRuntimeConfig()
  const headers = import.meta.server ? useRequestHeaders(['cookie']) : undefined
  return useFetch<T>(path, {
    baseURL: import.meta.server ? config.apiBase : '',
    key: opts.key ?? (typeof path === 'string' ? path : undefined),
    query: opts.query,
    headers,
  })
}

// Post JSON to the API from the browser.
export function post<T>(path: string, body: Record<string, unknown> = {}) {
  return $fetch<T>(path, { method: 'POST', body })
}

export interface Mission {
  id: string
  source: string
  kind: string
  title: string
  url: string
  currency?: string
  reward_min?: number
  reward_max?: number
  pays_cash: boolean
  scope_count: number
  asset_types: string[]
  first_seen?: string
}

export interface SourceStats {
  source: string
  label: string
  open: number
  paying: number
  top_reward?: number
  top_currency?: string
  last_imported?: string
}

export interface Stats {
  open: number
  paying: number
  sources: SourceStats[]
  samples: Mission[]
}

export interface Account {
  email: string
  created_at: string
  work_optin: boolean
  work_optin_at?: string
}

export const sourceLabels: Record<string, string> = {
  hackerone: 'HackerOne', bugcrowd: 'Bugcrowd', intigriti: 'Intigriti', yeswehack: 'YesWeHack',
}

const symbols: Record<string, string> = { USD: '$', EUR: '€', GBP: '£' }

export function money(n?: number, currency?: string) {
  if (!n) return ''
  const s = symbols[currency ?? ''] ?? ''
  const v = n >= 1_000_000 ? `${+(n / 1_000_000).toFixed(1)}M` : n >= 10_000 ? `${Math.round(n / 1000)}k` : n.toLocaleString('en')
  return s ? `${s}${v}` : `${v} ${currency ?? ''}`.trim()
}

export function reward(m: Mission) {
  if (!m.pays_cash) return 'No cash (disclosure)'
  if (!m.reward_max) return 'Pays cash'
  if (m.reward_min) return `${money(m.reward_min, m.currency)} – ${money(m.reward_max, m.currency)}`
  return `up to ${money(m.reward_max, m.currency)}`
}

// Per-visit funnel: a random id kept for this tab only; no email, no IP.
let visitId = ''
export function track(step: number) {
  if (import.meta.server) return
  if (!visitId) {
    try { visitId = sessionStorage.getItem('bt_visit') ?? '' } catch {}
    if (!visitId) {
      visitId = Array.from(crypto.getRandomValues(new Uint8Array(12)), b => b.toString(16).padStart(2, '0')).join('')
      try { sessionStorage.setItem('bt_visit', visitId) } catch {}
    }
  }
  let ref = ''
  try {
    const q = new URLSearchParams(location.search).get('ref')
    if (q) sessionStorage.setItem('bt_ref', q)
    ref = (sessionStorage.getItem('bt_ref') ?? '').toLowerCase().replace(/[^a-z0-9_-]/g, '').slice(0, 40)
  } catch {}
  $fetch('/api/visits', { method: 'POST', body: { visit_id: visitId, ref, step } }).catch(() => {})
}
