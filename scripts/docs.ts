import { existsSync } from 'node:fs'
import { mkdir, writeFile } from 'node:fs/promises'
import { checkOutput, checkSources, docsBase, DOCS_OUTPUT, readRelease } from './docs-site.ts'

async function execute(command: string[]): Promise<void> {
  const CHILD = Bun.spawn(command, { stdin: 'inherit', stdout: 'inherit', stderr: 'inherit' })
  const STATUS = await CHILD.exited
  if (STATUS !== 0) throw new Error(`Command failed (${STATUS}): ${command.join(' ')}`)
}

const COMMAND = process.argv[2]
if (!['dev', 'check', 'build', 'preview'].includes(COMMAND ?? '')) {
  throw new Error('Usage: bun run scripts/docs.ts dev|check|build|preview')
}
if (COMMAND === 'preview') {
  await execute([process.execPath, 'node_modules/vitepress/bin/vitepress.js', 'preview', 'docs', ...process.argv.slice(3)])
} else {
  await checkSources()
  if (!existsSync('build/docs-release.json')) {
    if (process.env.CI) throw new Error('Missing docs-input artifact; preview defaults are forbidden in CI')
    await execute(['go', 'run', './cmd/ssha-pages', '--docs-preview'])
  }
  const RELEASE = await readRelease()
  if (RELEASE.preview) console.warn('Building a local preview: example downloads are not real releases.')
  if (COMMAND === 'dev') {
    await execute([process.execPath, 'node_modules/vitepress/bin/vitepress.js', 'dev', 'docs', ...process.argv.slice(3)])
  } else {
    await execute([process.execPath, 'node_modules/typescript/bin/tsc', '--noEmit'])
    await execute([process.execPath, 'node_modules/vitepress/bin/vitepress.js', 'build', 'docs'])
    const FILES = await checkOutput(DOCS_OUTPUT, docsBase(RELEASE))
    if (!RELEASE.preview && COMMAND === 'build') {
      await mkdir('build', { recursive: true })
      await writeFile('build/docs.json', JSON.stringify({
        version: RELEASE.version,
        commit: RELEASE.commit,
        pages_url: RELEASE.pages_url,
        files: FILES
      }, null, 2) + '\n', { mode: 0o600 })
    }
    console.log(`Checked ${Object.keys(FILES).length} public documentation files, including links and fragments.`)
  }
}
