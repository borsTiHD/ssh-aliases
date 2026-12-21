import { defineConfig } from 'vitepress'
import { docsBase, readRelease, USER_PAGES } from '../../scripts/docs-site.ts'

const RELEASE = await readRelease()
const RELEASE_NOTE = RELEASE.preview
  ? '::: warning Local preview\nThis is a documentation preview, not a published release. Example download links are not usable.\n:::'
  : `Documentation for **ssha ${RELEASE.version}**.`
const QUICK_INSTALLATION = `\`\`\`sh\n${RELEASE.quick_installation}\n\`\`\``

export default defineConfig({
  srcDir: 'website',
  srcExclude: [],
  lang: 'en-US',
  title: 'ssha',
  description: 'Bring your local aliases into an interactive remote Bash session using OpenSSH.',
  base: docsBase(RELEASE),
  cleanUrls: false,
  markdown: {
    config(markdown) {
      markdown.core.ruler.before('normalize', 'ssha-release', state => {
        state.src = state.src
          .replaceAll('<!-- SSHA_RELEASE -->', RELEASE_NOTE)
          .replaceAll('<!-- SSHA_INSTALLATION -->', RELEASE.installation)
          .replaceAll('<!-- SSHA_QUICK_INSTALLATION -->', QUICK_INSTALLATION)
      })
    }
  },
  transformPageData(page) {
    if (!USER_PAGES.some(name => name === page.relativePath)) {
      throw new Error(`Unapproved documentation page: ${page.relativePath}`)
    }
  },
  themeConfig: {
    nav: [
      { text: 'Guide', link: '/quickstart' },
      { text: 'Install', link: '/installation' },
      { text: 'Downloads', link: `${RELEASE.pages_url}/` }
    ],
    sidebar: [
      {
        text: 'Get started',
        items: [
          { text: 'Overview', link: '/' },
          { text: 'Installation', link: '/installation' },
          { text: 'Quickstart', link: '/quickstart' }
        ]
      },
      {
        text: 'Use ssha',
        items: [
          { text: 'Alias files', link: '/aliases' },
          { text: 'Commands', link: '/commands' },
          { text: 'Shell integration', link: '/shell-integration' },
          { text: 'SSH configuration', link: '/ssh-configuration' },
          { text: 'Updates', link: '/updates' },
          { text: 'Troubleshooting', link: '/troubleshooting' },
          { text: 'Connection lifecycle', link: '/connection' }
        ]
      },
      {
        text: 'Reference',
        items: [
          { text: 'JSON output', link: '/reference/json' },
          { text: 'Environment variables', link: '/reference/environment' }
        ]
      }
    ],
    search: { provider: 'local' },
    outline: { level: [2, 3], label: 'On this page' },
    footer: {
      message: RELEASE.preview ? 'Local preview - not a published release' : `Documentation for ssha ${RELEASE.version}`
    }
  }
})
