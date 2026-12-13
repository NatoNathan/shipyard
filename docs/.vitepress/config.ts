import { defineConfig } from 'vitepress'
import llmstxt from 'vitepress-plugin-llms'

const repo = 'https://github.com/NatoNathan/shipyard'

export default defineConfig({
  title: 'Shipyard',
  description:
    'Semantic versioning, changelogs and releases for monorepos and single-package repositories.',
  lang: 'en-GB',
  cleanUrls: true,
  lastUpdated: true,
  // README.md and node_modules live next to the content; only the site pages are built.
  srcExclude: ['**/node_modules/**', 'README.md'],
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/logo.svg' }],
    ['meta', { name: 'theme-color', content: '#0C1726' }],
  ],
  sitemap: { hostname: 'https://shipyard.tamez.dev' },
  vite: {
    plugins: [
      llmstxt({
        title: 'Shipyard',
        description: 'Semantic versioning, changelogs and releases for monorepos and single-package repositories.',
      }),
    ],
  },
  markdown: {
    config(md) {
      // The docs are full of Go template syntax ({{ .Version }}) in inline code.
      // Mark inline code v-pre so Vue doesn't try to evaluate it; fences already are.
      const render = md.renderer.rules.code_inline!
      md.renderer.rules.code_inline = (tokens, idx, options, env, self) =>
        render(tokens, idx, options, env, self).replace(/^<code/, '<code v-pre')

      // Reference pages link to sections of the repository README, which isn't
      // part of the site. Point those links at the matching guide pages.
      const readmeTargets: Record<string, string> = {
        '#basic-usage': '/guide/quick-start',
        '#development': '/guide/ci',
      }
      const linkOpen = md.renderer.rules.link_open!
      md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
        const href = tokens[idx].attrGet('href') ?? ''
        const m = href.match(/^(?:\.\.\/)+README\.md(#.*)?$/)
        if (m) tokens[idx].attrSet('href', readmeTargets[m[1] ?? ''] ?? `${repo}#readme`)
        return linkOpen(tokens, idx, options, env, self)
      }

      // CHANGELOG.md is generated from consignment summaries, which can contain
      // text like `--remote <url>`. Show raw HTML there as text, not markup.
      for (const rule of ['html_inline', 'html_block'] as const) {
        const original = md.renderer.rules[rule]!
        md.renderer.rules[rule] = (tokens, idx, options, env, self) =>
          env.relativePath === 'changelog.md' && !/^<\/?div( v-pre)?>\s*$/.test(tokens[idx].content)
            ? md.utils.escapeHtml(tokens[idx].content)
            : original(tokens, idx, options, env, self)
      }
    },
  },

  themeConfig: {
    logo: '/logo.svg',
    nav: [
      { text: 'Guide', link: '/guide/introduction', activeMatch: '/guide/' },
      { text: 'Reference', link: '/configuration', activeMatch: '^/(reference/|configuration|consignment-format|tag-generation)' },
      { text: 'Changelog', link: '/changelog' },
    ],
    sidebar: {
      '/': [
        {
          text: 'Getting started',
          items: [
            { text: 'What is Shipyard?', link: '/guide/introduction' },
            { text: 'Installation', link: '/guide/installation' },
            { text: 'Quick start', link: '/guide/quick-start' },
            { text: 'Core concepts', link: '/guide/concepts' },
          ],
        },
        {
          text: 'Guides',
          items: [
            { text: 'Monorepos', link: '/guide/monorepos' },
            { text: 'Prereleases and snapshots', link: '/guide/prereleases' },
            { text: 'Continuous integration', link: '/guide/ci' },
            { text: 'Custom metadata', link: '/guide/metadata' },
            { text: 'AI agents', link: '/guide/ai-agents' },
            { text: 'Examples', link: '/guide/examples' },
            { text: 'Upgrading Shipyard', link: '/guide/upgrading' },
          ],
        },
        {
          text: 'Configuration',
          items: [
            { text: 'shipyard.yaml', link: '/configuration' },
            { text: 'Consignment format', link: '/consignment-format' },
            { text: 'Tag templates', link: '/tag-generation' },
            { text: 'Ecosystems', link: '/reference/ecosystems' },
          ],
        },
        {
          text: 'CLI',
          collapsed: false,
          items: [
            { text: 'init', link: '/reference/init' },
            { text: 'add', link: '/reference/add' },
            { text: 'status', link: '/reference/status' },
            { text: 'version', link: '/reference/version' },
            { text: 'release', link: '/reference/release' },
            { text: 'release-notes', link: '/reference/release-notes' },
            { text: 'remove', link: '/reference/remove' },
            { text: 'tags', link: '/reference/tags' },
            { text: 'validate', link: '/reference/validate' },
            { text: 'config show', link: '/reference/config-show' },
            { text: 'upgrade', link: '/reference/upgrade' },
            { text: 'completion', link: '/reference/completion' },
          ],
        },
        {
          text: 'CLI: prereleases',
          items: [
            { text: 'version prerelease', link: '/reference/prerelease' },
            { text: 'version promote', link: '/reference/promote' },
            { text: 'version snapshot', link: '/reference/snapshot' },
          ],
        },
      ],
    },
    socialLinks: [{ icon: 'github', link: repo }],
    search: { provider: 'local' },
    editLink: {
      pattern: `${repo}/edit/main/docs/:path`,
      text: 'Edit this page on GitHub',
    },
    outline: { level: [2, 3] },
    footer: {
      message: 'Released under the MIT License.',
      copyright: 'Built from the docs folder of NatoNathan/shipyard.',
    },
  },
})
