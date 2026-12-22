const API_URL = 'https://api.github.com/repos/borsTiHD/ssh-aliases/releases/latest'

export interface LatestRelease {
  readonly version: string
  readonly published: string
}

function parseRelease(value: unknown): LatestRelease {
  if (typeof value === 'object' && value !== null &&
    'tag_name' in value && typeof value.tag_name === 'string' && /^v\d+\.\d+\.\d+$/.test(value.tag_name) &&
    'published_at' in value && typeof value.published_at === 'string') {
    const PUBLISHED = new Date(value.published_at)
    if (!Number.isNaN(PUBLISHED.getTime())) {
      return { version: value.tag_name, published: PUBLISHED.toLocaleDateString('en', { dateStyle: 'medium' }) }
    }
  }
  throw new Error('Unexpected release data')
}

async function requestRelease(): Promise<LatestRelease | undefined> {
  try {
    const RESPONSE = await fetch(API_URL, {
      headers: { Accept: 'application/vnd.github+json' },
      signal: AbortSignal.timeout(5000)
    })
    if (!RESPONSE.ok) throw new Error(`HTTP ${RESPONSE.status}`)
    return parseRelease(await RESPONSE.json())
  } catch (error) {
    console.warn('ssha: loading release details failed', error)
    return undefined
  }
}

let pending: Promise<LatestRelease | undefined> | undefined

// One request per page load: anonymous API calls are limited per IP address.
export function loadLatestRelease(): Promise<LatestRelease | undefined> {
  pending ??= requestRelease()
  return pending
}
