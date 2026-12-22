import { checkOutput, checkSources, DOCS_BASE, DOCS_OUTPUT } from './docs-site.ts'

async function execute(command: string[]): Promise<void> {
  const CHILD = Bun.spawn(command, { stdin: 'inherit', stdout: 'inherit', stderr: 'inherit' })
  const STATUS = await CHILD.exited
  if (STATUS !== 0) throw new Error(`Command failed (${STATUS}): ${command.join(' ')}`)
}

const VITEPRESS = [process.execPath, 'node_modules/vitepress/bin/vitepress.js']
const COMMAND = process.argv[2]
switch (COMMAND) {
  case 'preview':
    await execute([...VITEPRESS, 'preview', 'docs', ...process.argv.slice(3)])
    break
  case 'dev':
    await checkSources()
    await execute([...VITEPRESS, 'dev', 'docs', ...process.argv.slice(3)])
    break
  case 'build':
    await checkSources()
    await execute([process.execPath, 'node_modules/typescript/bin/tsc', '--noEmit'])
    await execute([...VITEPRESS, 'build', 'docs'])
    console.log(`Checked ${await checkOutput(DOCS_OUTPUT, DOCS_BASE)} public documentation files, including links and fragments.`)
    break
  default:
    throw new Error('Usage: bun run scripts/docs.ts dev|build|preview')
}
