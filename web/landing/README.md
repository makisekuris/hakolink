# HakoLink landing page

The public homepage shows how to share and receive files. Append `#download` to the homepage URL to open the desktop downloads. The Vue app renders to static HTML at build time. The Go service serves the LAN download and upload pages separately.

## Run locally

Use Node.js 24 and the pnpm version specified in [package.json](package.json). From the repository root, run

```sh
cd web/landing
pnpm install --frozen-lockfile
pnpm dev
```

## Desktop downloads

The browser can mark a matching operating system or recommend a specific 64-bit build when it reports the architecture and bitness. Detection runs locally after the page loads. All six links stay available, including when JavaScript is disabled.

The browser reads `./release.json` and updates the version, preview label and six download links together. If the request or [manifest validation](src/lib/releases.ts) fails, the links from the last full build remain usable. Those links can point to an older release. The **所有版本** link always opens [GitHub Releases](https://github.com/makisekuris/hakolink/releases).

## Deploy to GitHub Pages

Choose **GitHub Actions** as the source in [Settings → Pages](https://github.com/makisekuris/hakolink/settings/pages). Run the [Pages workflow](../../.github/workflows/pages.yml) manually on `main` for a full deployment or retry. Relative URLs support both `/hakolink/` and a custom domain root.

| Event                                                              | What Pages publishes                                           |
| ------------------------------------------------------------------ | -------------------------------------------------------------- |
| Homepage, shared asset or Pages workflow change on `main`          | A tested static build with the current release manifest        |
| Successful [Release workflow](../../.github/workflows/release.yml) | The previous successful site with only `release.json` replaced |

Every run checks the most recently published release, including prereleases. The [manifest script](scripts/release.ts) checks the names, upload status, sizes and GitHub download URLs of all six desktop packages. A missing or invalid package stops deployment and leaves the live site untouched.

Release updates reuse the Pages artifact when its source files match `main`. The workflow requests 90 days of retention. If the artifact is missing, expired or out of date, Pages builds the homepage from `main`. A full build uses the verified tag as `VITE_RELEASE_TAG` for the static links. Local offline builds have a known published tag as a fallback.

To attach a subdomain, [configure the custom domain in Pages](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site/managing-a-custom-domain-for-your-github-pages-site) before adding the CNAME in Cloudflare DNS. Point the subdomain to `makisekuris.github.io`. Check the homepage and `release.json` over HTTPS.

## Build and preview

```sh
pnpm build
pnpm preview
```

The production site is in `dist/`. Any static web server can serve this directory. The generated HTML includes the heading, instructions for both transfer directions and all six desktop downloads.

To preview the published metadata locally, run the following from `web/landing` with the GitHub CLI, jq and Node.js 24. The manifest goes into `dist/` after Vite finishes cleaning and building the directory.

```sh
gh api --paginate --slurp 'repos/makisekuris/hakolink/releases?per_page=100' |
  jq 'add' | node scripts/release.ts > dist/release.json
```

Run `pnpm typecheck`, `pnpm lint`, `pnpm format:check`, and `pnpm test` to check frontend changes.
