# Zacscript playground

Run `npm ci` and `npm run build` in this directory with Go 1.27, Node 24 and Python 3 installed. Serve `dist` with `python3 -m http.server 8000 -d dist` and open `/zacscript/` on that server. Rebuild after editing Go or web sources.

Run `npx playwright install chromium` once or set `CHROME_PATH` to an installed Chrome executable. `npm test` serves the build at the project path and checks the examples, diagnostics, Stop, resource limits, draft privacy and isolation between runs.

Each Run starts a fresh worker and VM with contract checks on by default, like `-contracts` on the CLI. In **Trust but verify** and **Contracts**, switch **Verify contracts** off and run the same draft again to skip `require` and `ensure`. Types, assertions and bounds checks stay active, and the compiler still rejects side effects in contract clauses. Selecting or resetting a lesson turns verification back on.

Use Stop at any time. The playground allows 64 KiB each for source and output, times out after five seconds and checks for WebAssembly memory growth beyond 64 MiB. Drafts stay in the browser until reload. See [Playground security and privacy](../docs/playground-security.md) for what these limits cover and the requirements for future editor features.

Choose **Learn delegation** for four lessons based on ADR 0009. Each lesson has an editable program, a prediction, an explanation and a change to try. The last two deliberately raise errors: a replacement lacks a required method, then a team tries to create a forwarding loop. Links such as `#delegation/replace-component` open a particular lesson without sharing draft code. Reloading keeps the lesson selection but discards edits.

In **Keep the state with the component**, open the JavaScript comparison and press **Run JavaScript**. It executes the displayed, read-only example in a fresh browser worker and displays its actual output separately from WASM output. The JavaScript prints `true`; the original Zacscript prints `false`. Reset or changing lessons clears the comparison, and a five-second deadline stops a stalled comparison.

The section selector has three choices: **Principles** for the key language decisions, **Tutorials** for syntax and worked examples, and **Playground** for a blank editor. The playground opens directly to Principles, starting with Delegation’s first lesson. There are no separate overview steps: expand a principle and choose a lesson, or click a principle with a single example to run it directly. Tutorials groups **Getting started** and the other chapters in the lesson list. Previous and Next stay within the selected section. The free editor keeps its draft while you visit lessons; reloading `#playground` opens it blank again. The separate Star Wars lessons have been removed.

**Trust but verify** has five lessons covering caller and implementation obligations, behavioural correctness, types, always-on assertions and documentation tests. Open `#trust-but-verify/documentation` and press **Test** to execute the `///` assertions in real WASM. It uses the CLI’s `-test` runner: every test gets fresh declarations, normal top-level work is skipped, and failed examples report **Tests failed**. Other lessons use **Run**.

**Nothing consequential should be hidden in plain sight** has five mutation lessons. Open `#mutation/discover` to compare the Python chocolate example and inspect possible side effects. **Effects** uses the same deterministic analysis as CLI `-explain`, in a bounded worker, without executing the source or using AI. The static Python comparison is not executed. **Strict mutation checks** affects Run, not the ordinary-mode Effects report or live draft diagnostics; switching lessons or resetting clears strict mode. Both controls are also available in the free editor.

**Why should a programming language be boring?** has four Star Wars-inspired diagnostic lessons at `#diagnostics`. **Check** and **Check & lint** use the CLI checking paths without running the program. The first reports compile errors; the second also reports advisory warnings. Run shows runtime errors. The output includes actual diagnostic locations, and completed checks or runs mark corresponding editor lines (red for errors, amber for warnings) for the exact draft. Editing clears these marks. Live compiler underlines continue to work. Check controls are also available in the free editor.

Pause while typing to see compiler errors without running the draft. Hover over an underline for the message. Type a keyword or built-in name, or press Ctrl+Space to open suggestions. The editor checks drafts locally without AI.

For an optional explanation, select code or wait for a compiler error and click **Explain**. Review [what Gemini Nano uses](../docs/playground-security.md#explain-asks-before-every-request) before allowing a request. Chrome may download the model. Browser tests simulate the Prompt API and do not download it.

## GitHub Pages

Before the first deployment, check that there is no existing project site to preserve, then select **Settings → Pages → Source → GitHub Actions**. The [workflow](../.github/workflows/static.yml) builds and tests pull requests. It publishes the contents of `dist/zacscript` on pushes to `main` or a manual run on `main`. GitHub supplies the `/zacscript/` prefix. Keep asset URLs relative and generated files out of Git.
