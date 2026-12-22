import { defineConfig } from 'vitepress'
import { DOCS_BASE, USER_PAGES } from '../../scripts/docs-site.ts'

export default defineConfig({
  srcDir: 'website',
  srcExclude: [],
  lang: 'en-US',
  title: 'ssha',
  description: 'Bring your local aliases into an interactive remote Bash session using OpenSSH.',
  base: DOCS_BASE,
  cleanUrls: false,
  transformPageData(page) {
    if (!USER_PAGES.some(name => name === page.relativePath)) {
      throw new Error(`Unapproved documentation page: ${page.relativePath}`)
    }
  },
  themeConfig: {
    nav: [
      { text: 'Guide', link: '/quickstart' },
      { text: 'Install', link: '/installation' },
      { text: 'Downloads', link: 'https://borstihd.github.io/ssh-aliases/' }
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
    outline: { level: [2, 3], label: 'On this page' }
  }
})
