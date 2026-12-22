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

export const DOCS_BASE = '/ssh-aliases/docs/'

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

export async function checkOutput(directory: string, base: string): Promise<number> {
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
  return FILES.length
}
