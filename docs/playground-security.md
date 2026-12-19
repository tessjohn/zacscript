# Playground security and privacy

The [playground](../playground/README.md) compiles and runs Zacscript in the browser. These safeguards apply to the playground only. They do not restrict the CLI or make arbitrary programs safe to run.

## What Run limits today

The page reuses the compiled Go WebAssembly module. Each run gets a fresh worker and VM, and only one run can be active per page. Stop, Reset and lesson changes terminate the worker and cancel its deadline. The page ignores late messages from previous workers.

| Resource | What happens |
| --- | --- |
| Source | Run rejects drafts over 64 KiB of UTF-8 before starting a worker. You can still edit the draft. This does not limit paste size or editor history. |
| Time | The page starts a five-second timer when it sends the draft to the worker. This includes worker startup after dispatch, Zacscript compilation and execution. Downloading and compiling the interpreter happen first. |
| Output | Standard output and diagnostics share 64 KiB per run. The worker stops on overflow. Clear only clears the display. |
| Memory | After Go grows WebAssembly linear memory, the worker stops if it exceeds 64 MiB. A single allocation can overshoot the threshold. This check excludes JavaScript, the editor and other browser memory. |

The status below Output explains why a run stopped. A timeout keeps text already displayed. Edit the draft and press Run again without reloading.

These are **best-effort limits**. Browsers can delay timers in background tabs or run out of memory before a check fires. The memory check relies on Go's `runtime.resetMemoryDataView` hook in `wasm_exec.js`. When upgrading Go, rebuild with the matching shim and run the browser tests, including the growing-string case.

The delegation lesson also offers **Run JavaScript** for its bundled, read-only comparison. That button runs only the displayed comparison, never an editor draft, in a separate JavaScript worker. Completion, errors, Reset and lesson changes terminate that worker and release its script URL; a five-second deadline stops a stalled run. Its output stays separate from Zacscript output. The WASM memory limit does not apply to this worker, and it is not a sandbox for arbitrary JavaScript.

## What leaves the page today

GitHub Pages receives ordinary requests for static assets, including fonts, the interpreter and worker script. The playground sends no draft or output with those requests. It keeps each lesson's edits in memory, restores the bundled examples on reload and writes code to the system clipboard only on request. Reloading does not erase clipboard contents.

Keep source, output and diagnostic excerpts out of URLs, telemetry and error reports. Render program output as text. To check a release build, run the playground tests and inspect network requests while editing, checking and running a distinctive draft. Check that reload discards it.

## Live checks compile drafts without running them

After a 250 ms editing pause, CodeMirror checks the draft in a separate worker. The worker reuses the interpreter module but creates a fresh VM and chunk for each compilation. It never calls `Interpret` or `interpretChunk`. It converts byte ranges to UTF-16 offsets and returns up to 100 compiler errors. CodeMirror applies results only to the matching document snapshot. Keyword and built-in suggestions use a local list.

Live checks skip drafts above the same source limit. Each worker has its own five-second deadline and 64 MiB memory check, so the two workers can use more than 64 MiB together. If analysis stalls, the page terminates that worker and retries on the next edit. Run remains independent. A missing underline does not guarantee a valid script.

A future desktop [language server](https://microsoft.github.io/language-server-protocol/overview) can reuse the compiler over standard input and output. It should track document versions, publish zero-based ranges in the negotiated encoding and clear diagnostics on correction or close. The browser needs no server.

Before release, check that `var total = ;` highlights only `;`, even after an emoji in a string on the same line. Correcting the expression or switching lessons must clear the error. Analyzing `print 42; while (true) {}` must produce no output and never start the loop.

## Effects explains possible mutations without executing the draft

**Effects** uses the compiler’s `-explain` analysis in a fresh, independent analysis worker. It compiles the current snapshot without interpreting code. It never contacts an AI model. The source and serialized report are each limited to 64 KiB; the worker has a five-second deadline and the same best-effort 64 MiB WASM memory check. Closing the dialog terminates outstanding analysis and discards its results. Reports are rendered as text and remain in the dialog until closed. Selecting a line filters the snapshot locally. No detected mutation is not a proof of purity; the first phase reports unresolved effects as unknown.

## Explain asks before every request

Select code or wait for an editor error, then choose **Explain**. If there are several choices, pick one and review the preview. **Allow once & explain** lets the page check availability and request one explanation. Opening the dialog, changing the choice and declining do not access the model. Editing, completion, compiler checks and Run work without AI.

The playground uses only the [built-in Prompt API](https://developer.chrome.com/docs/ai/prompt-api) in Google Chrome 148 or later on supported desktops. Open the page directly over HTTPS or localhost. Hardware, available space and browser policy can prevent access. Chrome may [download Gemini Nano](https://developer.chrome.com/docs/ai/understand-built-in-model-management) using several GB of data and disk space. Running it uses memory, processing power and battery. Once the model is installed, inference works offline in the loaded page. Reloading the playground may still require a connection.

Each request starts a fresh session. It receives the primary selection **or** one compiler message with its location and marked text, plus instructions and short notes from the [language guide](language-specification.md). The preview limit is 4,000 UTF-16 units. Check for private text before allowing access. The page adds no surrounding lines, other errors, output or conversation history. It sends no prompts to a server and has no cloud fallback.

**Cancel** or Escape stops the request and discards late results. Chrome manages the model separately, so cancelling may not stop a shared download or free disk space. Closing clears the preview and explanation. Treat answers as plain text that can be wrong. The compiler decides whether a program is valid. Explain never changes or runs code.

The browser tests simulate the Prompt API. To check a real installation, explain `print 42;`, then try the marked `;` in `var total = ;`. Verify the compiler error stays visible after closing. With the page still open and the model installed, disconnect and try another selection. Check that cancelling leaves Run usable.
