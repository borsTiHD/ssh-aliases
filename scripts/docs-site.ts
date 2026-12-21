import { lstat, readFile, readdir } from 'node:fs/promises'
import { extname, join } from 'node:path'

export const USER_PAGES = [
  'index.md',
  'quickstart.md',
  'installation.md',
  'aliases.md',
  'commands.md',
  'shell-integration.md',
  'ssh-configuration.md',
  'updates.md',
  'troubleshooting.md',
  'connection.md',
  'reference/json.md',
  'reference/environment.md'
] as const

export const DOCS_OUTPUT = 'docs/.vitepress/dist'

export interface DocsRelease {
  readonly version: string
  readonly commit: string
  readonly pages_url: string
  readonly installation: string
  readonly quick_installation: string
  readonly preview: boolean
}

function isDocsRelease(value: unknown): value is DocsRelease {
  return typeof value === 'object' && value !== null &&
    'version' in value && typeof value.version === 'string' &&
    'commit' in value && typeof value.commit === 'string' &&
    'pages_url' in value && typeof value.pages_url === 'string' &&
    'installation' in value && typeof value.installation === 'string' &&
    'quick_installation' in value && typeof value.quick_installation === 'string' &&
    'preview' in value && typeof value.preview === 'boolean'
}

export async function readRelease(): Promise<DocsRelease> {
  const INPUT: unknown = JSON.parse(await readFile('build/docs-release.json', 'utf8'))
  if (!isDocsRelease(INPUT) ||
    !/^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/.test(INPUT.version) ||
    !/^https:\/\/[A-Za-z0-9.-]+(:[0-9]+)?(\/[A-Za-z0-9._~%/-]*)?$/.test(INPUT.pages_url) ||
    !INPUT.installation.includes('## Installation methods') ||
    !INPUT.quick_installation.startsWith('bash -o pipefail -c ')) {
    throw new Error('Invalid documentation release input; run docs:prepare locally or docs-input in the release workflow')
  }
  if (INPUT.preview) {
    if (process.env.CI || INPUT.version !== 'v0.0.0' || INPUT.commit !== '') {
      throw new Error('Preview documentation cannot be built in CI or used as release data')
    }
  } else if (!/^([a-f0-9]{40}|[a-f0-9]{64})$/.test(INPUT.commit) ||
    (process.env.CI && (INPUT.commit !== process.env.GITHUB_SHA || INPUT.version !== process.env.GITHUB_REF_NAME ||
      process.env.GITHUB_REF_TYPE !== 'tag'))) {
    throw new Error('Documentation input does not match this stable release commit')
  }
  return INPUT
}

export function docsBase(release: DocsRelease): string {
  return `${new URL(release.pages_url).pathname.replace(/\/$/, '')}/docs/`
}

export async function regularFiles(directory: string): Promise<string[]> {
  const ROOT = await lstat(directory)
  if (!ROOT.isDirectory() || ROOT.isSymbolicLink()) {
    throw new Error(`Expected a real documentation directory: ${directory}`)
  }
  const FILES: string[] = []
  for (const ENTRY of await readdir(directory, { withFileTypes: true })) {
    const PATH = join(directory, ENTRY.name)
    if (ENTRY.isDirectory()) {
      for (const FILE of await regularFiles(PATH)) {
        FILES.push(`${ENTRY.name}/${FILE}`)
      }
    } else if (ENTRY.isFile()) {
      FILES.push(ENTRY.name)
    } else {
      throw new Error(`Non-regular documentation file: ${PATH}`)
    }
  }
  return FILES.sort()
}

export async function checkSources(directory = 'docs/website'): Promise<void> {
  const FILES = await regularFiles(directory)
  if (FILES.join('\n') !== [...USER_PAGES].sort().join('\n')) {
    throw new Error(`Documentation sources must match the approved page list; no internal documents, symlinks or public assets are allowed:\n${FILES.join('\n')}`)
  }
  for (const NAME of FILES) {
    const SOURCE = await readFile(join(directory, NAME), 'utf8')
    if (/<!--\s*@include:|^\s*<<<|<script\b/i.test(SOURCE)) {
      throw new Error(`Documentation must be self-contained; file includes, code imports and script blocks are not allowed: ${NAME}`)
    }
  }
}

interface HtmlPage {
  readonly ids: Set<string>
  readonly links: string[]
}

async function parseHtml(path: string): Promise<HtmlPage> {
  const PAGE: HtmlPage = { ids: new Set(), links: [] }
  const REWRITER = new HTMLRewriter()
    .on('[id]', { element(element) {
      const ID = element.getAttribute('id')
      if (ID) PAGE.ids.add(ID)
    } })
    .on('[href]', { element(element) {
      const LINK = element.getAttribute('href')
      if (LINK) PAGE.links.push(LINK)
    } })
    .on('[src]', { element(element) {
      const LINK = element.getAttribute('src')
      if (LINK) PAGE.links.push(LINK)
    } })
  await REWRITER.transform(new Response(await readFile(path))).text()
  return PAGE
}

export async function checkOutput(directory: string, base: string): Promise<Record<string, string>> {
  const FILES = await regularFiles(directory)
  const HTML_PAGES = new Set<string>(['404.html', ...USER_PAGES.map(page => page.replace(/\.md$/, '.html'))])
  const FILE_SET = new Set(FILES)
  for (const NAME of HTML_PAGES) {
    if (!FILE_SET.has(NAME)) throw new Error(`Missing documentation page: ${NAME}`)
  }
  for (const NAME of FILES) {
    const ASSET = NAME.startsWith('assets/') && !NAME.split('/').some(part => part.startsWith('.')) &&
      ['.js', '.css', '.woff2', '.svg', '.png', '.jpg', '.jpeg', '.webp', '.ico', '.json'].includes(extname(NAME))
    if (!HTML_PAGES.has(NAME) && !ASSET && NAME !== 'hashmap.json') {
      throw new Error(`Unexpected public documentation artifact: ${NAME}`)
    }
  }
  const PAGES = new Map<string, HtmlPage>()
  for (const NAME of HTML_PAGES) PAGES.set(NAME, await parseHtml(join(directory, NAME)))
  for (const [NAME, PAGE] of PAGES) {
    for (const LINK of PAGE.links) {
      if (/^(https?:|mailto:|data:|\/\/)/.test(LINK)) continue
      const URL_VALUE = new URL(LINK, `https://docs.invalid${base}${NAME}`)
      if (!URL_VALUE.pathname.startsWith(base)) {
        throw new Error(`Documentation link escapes its mount: ${NAME} -> ${LINK}`)
      }
      let TARGET = decodeURIComponent(URL_VALUE.pathname.slice(base.length))
      if (TARGET === '' || TARGET.endsWith('/')) TARGET += 'index.html'
      if (!FILE_SET.has(TARGET)) throw new Error(`Broken documentation link: ${NAME} -> ${LINK}`)
      if (URL_VALUE.hash && PAGES.has(TARGET) && !PAGES.get(TARGET)?.ids.has(decodeURIComponent(URL_VALUE.hash.slice(1)))) {
        throw new Error(`Broken documentation fragment: ${NAME} -> ${LINK}`)
      }
    }
  }
  const HASHES: Record<string, string> = {}
  for (const NAME of FILES) {
    const HASHER = new Bun.CryptoHasher('sha256')
    HASHES[NAME] = HASHER.update(await readFile(join(directory, NAME))).digest('hex')
  }
  return HASHES
}
