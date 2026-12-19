# HakoLink landing page

The public homepage shows how to share and receive files. Link to `/#download` to open the desktop downloads directly. The Vue app renders to static HTML at build time. The Go service serves the LAN download and upload pages separately.

## Run locally

Use Node.js 24 and the pnpm version specified in [package.json](package.json). From the repository root, run

```sh
cd web/landing
pnpm install --frozen-lockfile
pnpm dev
```

## Desktop downloads

The browser can mark a matching operating system or recommend a specific 64-bit build when it reports the architecture and bitness. Detection runs locally after the page loads. All six links stay available, including when JavaScript is disabled.

[Release links](src/lib/releases.ts) use a published tag so the static build works offline. When updating `publishedTag`, check that all six desktop packages are available in [GitHub Releases](https://github.com/makisekuris/hakolink/releases). The desktop working version can be ahead of a public release.

## Build and preview

```sh
pnpm build
pnpm preview
```

The production site is in `dist/`. Any static web server can serve this directory. The generated HTML includes the heading, instructions for both transfer directions and all six desktop downloads.

Run `pnpm typecheck`, `pnpm lint`, `pnpm format:check`, and `pnpm test` to check frontend changes.
