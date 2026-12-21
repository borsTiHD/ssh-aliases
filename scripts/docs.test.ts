import { afterEach, expect, test } from 'bun:test'
import { mkdtemp, mkdir, rm, symlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { checkOutput, checkSources, USER_PAGES } from './docs-site.ts'

const TEMP_DIRECTORIES: string[] = []

afterEach(async () => {
  for (const DIRECTORY of TEMP_DIRECTORIES.splice(0)) {
    await rm(DIRECTORY, { recursive: true })
  }
})

async function fixture(output: boolean): Promise<string> {
  const DIRECTORY = await mkdtemp(join(tmpdir(), 'ssha-docs-test-'))
  TEMP_DIRECTORIES.push(DIRECTORY)
  const NAMES = output
    ? ['404.html', ...USER_PAGES.map(page => page.replace(/\.md$/, '.html'))]
    : [...USER_PAGES]
  for (const NAME of NAMES) {
    const PATH = join(DIRECTORY, NAME)
    await mkdir(dirname(PATH), { recursive: true })
    await writeFile(PATH, output ? '<h1 id="content">User documentation</h1>' : '# User documentation')
  }
  return DIRECTORY
}

test('public sources reject additional internal content and symlinks', async () => {
  const DIRECTORY = await fixture(false)
  await checkSources(DIRECTORY)
  await writeFile(join(DIRECTORY, 'development.md'), 'Private development notes')
  await expect(checkSources(DIRECTORY)).rejects.toThrow('approved page list')
  await rm(join(DIRECTORY, 'development.md'))
  await rm(join(DIRECTORY, 'aliases.md'))
  await symlink('index.md', join(DIRECTORY, 'aliases.md'))
  await expect(checkSources(DIRECTORY)).rejects.toThrow('Non-regular')
})

test('approved pages cannot import internal documents', async () => {
  const DIRECTORY = await fixture(false)
  await writeFile(join(DIRECTORY, 'aliases.md'), '<!-- @include: ../ideas/internal.md -->')
  await expect(checkSources(DIRECTORY)).rejects.toThrow('self-contained')
})

test('output checks nested links and fragments under a project mount', async () => {
  const DIRECTORY = await fixture(true)
  await writeFile(join(DIRECTORY, 'index.html'), '<a href="/project/docs/reference/json.html#content">JSON</a>')
  const HASHES = await checkOutput(DIRECTORY, '/project/docs/')
  expect(HASHES['reference/json.html']).toMatch(/^[a-f0-9]{64}$/)
  await writeFile(join(DIRECTORY, 'index.html'), '<a href="/project/docs/reference/json.html#missing">JSON</a>')
  await expect(checkOutput(DIRECTORY, '/project/docs/')).rejects.toThrow('Broken documentation fragment')
  await writeFile(join(DIRECTORY, 'index.html'), '<a href="/project/docs/missing.html">Missing</a>')
  await expect(checkOutput(DIRECTORY, '/project/docs/')).rejects.toThrow('Broken documentation link')
})

test('output rejects private files even when not linked or indexed', async () => {
  const DIRECTORY = await fixture(true)
  await writeFile(join(DIRECTORY, 'plan.md'), 'Not public')
  await expect(checkOutput(DIRECTORY, '/docs/')).rejects.toThrow('Unexpected public')
  await rm(join(DIRECTORY, 'plan.md'))
  await writeFile(join(DIRECTORY, 'ideas.html'), '<h1>Not public</h1>')
  await expect(checkOutput(DIRECTORY, '/docs/')).rejects.toThrow('Unexpected public')
})
