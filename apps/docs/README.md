# Axern Documentation Site

This package builds the public documentation at [`axern.cofy-x.space`](https://axern.cofy-x.space) with Astro Starlight. The site is static, includes Pagefind search, and publishes through Cloudflare Pages.

## Content Boundary

`src/content/docs/` owns public user journeys for installation, CLI, SDKs, and concise platform concepts. English pages are normative. Files under `src/content/docs/zh-cn/` translate selected pages; missing translations use Starlight's explicit English fallback.

The repository [documentation guide](../../docs/README.md) links to current API behavior, engineering architecture, verification, and maintainer operations.

## Homepage

The English and Simplified Chinese homepages share components. Guide cards read localized titles and descriptions from the linked pages at build time. The Sandbox and Concurrent Runs controls illustrate the current execution model. All essential information must remain accessible without WebGL.

Check both languages on desktop and mobile in light and dark themes. Test keyboard navigation, reduced motion, code copying and internal links. Run `make docs-layout-check` for the built site in addition to `make docs-verify`.

Shared styles use one stable entrypoint at `src/styles/custom.css`:

- `tokens.css` defines theme and Axern design tokens.
- `shell.css` adapts the Starlight shell and shared documentation elements.
- `home.css` owns the homepage visual system and responsive behavior.

Keep responsive and reduced-motion rules with the surface they affect. Add a new stylesheet only when a new page-level surface has an independent visual contract.

## Local Development

```bash
pnpm install --frozen-lockfile
make docs-dev
make docs-verify
```

`docs-verify` checks Astro types, Markdown, Mermaid syntax, required assets, the production build, generated Pagefind data, and internal links.

The social preview is generated from the editable SVG source. Regenerate its checked-in 1200x630 PNG whenever the source changes:

```bash
make docs-social-card
```

Regenerate the CLI command reference from the freshly built source CLI with:

```bash
make docs-assets
```

The generated SVG uses actual command help and requires only Python's standard library. It shows command groups, not a deployed workload or performance measurement. Run `make docs-verify` after changing the reference.

## Publication

The GitHub Actions workflow builds the same static output and deploys `apps/docs/dist` with the pinned workspace Wrangler version. Configure the GitHub environment `production` with `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`. Set the repository variable `CLOUDFLARE_PAGES_PROJECT` when the Pages project is not named `axern-docs`.

Attach `axern.cofy-x.space` to that Pages project in Cloudflare. DNS and account provisioning remain operator-owned and are not encoded in this public repository.
