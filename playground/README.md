# Zacscript playground

Run `npm ci` and `npm run build` in this directory with Go 1.27, Node 24 and Python 3 installed. Serve `dist` with `python3 -m http.server 8000 -d dist` and open `/zacscript/` on that server. Rebuild after editing Go or web sources.

Run `npx playwright install chromium` once or set `CHROME_PATH` to an installed Chrome executable. `npm test` serves the build at the project path and checks the examples, diagnostics, Stop, output limit and isolation between runs.

The browser compiles the Go WebAssembly module once. Each Run starts a fresh worker and VM with contract checks enabled, like `-contracts` on the CLI. Stop terminates the worker, and output over 64 KiB stops a run. The editor keeps separate drafts for each example until you reload the page. Scripts never leave the browser.

## GitHub Pages

Before the first deployment, check that there is no existing project site to preserve, then select **Settings → Pages → Source → GitHub Actions**. The [workflow](../.github/workflows/static.yml) builds and tests pull requests. It publishes the contents of `dist/zacscript` on pushes to `main` or a manual run on `main`. GitHub supplies the `/zacscript/` prefix. Keep asset URLs relative and generated files out of Git.
