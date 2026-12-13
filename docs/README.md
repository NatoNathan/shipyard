# Shipyard docs

The markdown in this folder is the source for the docs site at https://shipyard.tamez.dev, built with [VitePress](https://vitepress.dev).

```sh
cd docs && bun install
bun run dev       # dev server with hot reload
bun run build     # production build; fails on dead links
```

- Pages are plain markdown so they also read well on GitHub. Avoid VitePress-only syntax in `configuration.md`, `consignment-format.md`, `tag-generation.md` and `reference/`.
- Navigation and sidebar: `.vitepress/config.ts`. A new page needs a sidebar entry there.
- Colours and fonts: `.vitepress/theme/custom.css` (CSS variables only).
- `changelog.md` includes the root `CHANGELOG.md`; `guide/examples.md` includes files from `examples/`. Edit the originals.
- Deploys run from `.github/workflows/docs.yml` on pushes to `main`.
