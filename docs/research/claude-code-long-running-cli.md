# Claude Code から長時間待機する CLI を呼ぶ方法

Research for [#3](https://github.com/backpaper0/qry/issues/3). Investigated 2026-12-24 against Claude Code v2.1.357 docs and behavior.

## TL;DR

- **Recommended invocation: `run_in_background: true`.** Claude Code returns a task ID and an output file path right away. Claude can read that file to get the URL printed at startup. When the process exits, Claude Code **automatically delivers the full output (stdout and stderr together) and the exit code** to Claude. Polling is not needed.
- In a local interactive session, **background commands have no time limit**. Foreground commands time out after 2 min by default (10 min max), but when the timeout hits, the process is **not killed. It moves to the background**. So even a foreground call keeps waiting, and the result still comes back.
- Unattended runs (`claude -p`, Agent SDK, CI, cloud sessions) **do have a time limit**: 30 min by default (10 min in a text-prompt `-p` run), up to 2 h. When the limit is reached, the command is stopped. `BASH_DEFAULT_TIMEOUT_MS` / `BASH_MAX_TIMEOUT_MS` can raise these limits.
- **stdout and stderr end up in the same output file / result, interleaved.** Whichever stream carries the URL, Claude can read it. But the answer JSON reaches Claude mixed with any stderr output. qry should either keep stdout as pure JSON (for scripts and pipes) and send human-facing messages to stderr, or emit the JSON as one line at the end.
- In Claude Code, a non-zero exit code shows up as an error (`isError: true` / `Exit code N`). The output is still fully visible. Using different exit codes for cancel and timeout is fine.
- Comparable patterns: `gh auth login --web` prints the URL to **stderr**, tries to open the browser, and on failure asks the user to open the URL by hand. MCP elicitation's URL mode is the protocol-level version of the same idea ("send the user to a URL, the server blocks until the interaction completes").

## 1. Bash tool timeout

Source: [Tools reference – Timeout and output limits](https://code.claude.com/docs/en/tools-reference#timeout-and-output-limits), [Environment variables](https://code.claude.com/docs/en/env-vars)

| Item | Value |
| - | - |
| Foreground default | `BASH_DEFAULT_TIMEOUT_MS` = 120000 (2 min) |
| Foreground max | `BASH_MAX_TIMEOUT_MS` = 600000 (10 min). The effective ceiling is the larger of the two |
| How it is set | Claude passes `timeout` per call. Users configure the env vars above (e.g. in the `env` block of `settings.json`) |
| Auto-backgrounding threshold | `CLAUDE_CODE_AUTO_BACKGROUND_TIMEOUT_MS` moves a command to the background earlier than its timeout (unset by default, minimum 2000) |

**When the timeout is exceeded** ([Foreground commands that move to the background](https://code.claude.com/docs/en/tools-reference#foreground-commands-that-move-to-the-background)):

> When a foreground command reaches its timeout, Claude Code can move it to the background.
> ... `Command did not complete within its 120s timeout and was moved to the background`, ... followed by the task ID and the path of the file the output is being written to.

In other words, the process is **not killed**. The exceptions are `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1` and `--bare` mode, where "a command that reaches its timeout stops instead" (it is stopped).

## 2. How `run_in_background` works

Sources: [Tools reference – Background commands](https://code.claude.com/docs/en/tools-reference#background-commands), [Interactive mode – Background Bash commands](https://code.claude.com/docs/en/interactive-mode#background-bash-commands)

- "Output is written to a file and Claude can retrieve it using the Read tool". The call returns a task ID and an output file path immediately.
- **Time limit**:
  - Local sessions (terminal, desktop app, VS Code): "no time limit on background commands"
  - Unattended sessions (`-p`, Agent SDK, CI, cloud): 30 min by default, or the `timeout` passed with `run_in_background`, up to 2 h. In a `-p` run whose prompt is passed as text, the default is 10 min. When the limit is reached, Claude Code stops the command and tells Claude: `Background command "<description>" was stopped after reaching its background time limit`.
  - Raising the limits: `BASH_DEFAULT_TIMEOUT_MS` > 1800000 replaces the 30 min default. `BASH_MAX_TIMEOUT_MS` > 7200000 raises the 2 h maximum (requires v2.1.285+).
- **Other ways it can stop**: when Claude Code exits (processes detached with `setsid` are stopped too), when output exceeds 5 GB, under memory pressure after 30+ min idle, and when the foreground subagent that started it finishes.
- **`claude -p`**: the run waits for background commands that the main conversation started, until they exit or hit their time limit, and then takes one more turn with the result ([Background tasks at exit](https://code.claude.com/docs/en/headless#background-tasks-at-exit)).

### Observed behavior (verified in this session, v2.1.357)

I ran a background command that simulates qry:

```sh
echo "URL(stdout): http://127.0.0.1:12345/"; echo "URL(stderr): http://127.0.0.1:12345/" >&2; sleep 20; echo '{"answer":"ok"}'; exit 3
```

1. Right after starting: `Command running in background with ID: ... Output is being written to: /tmp/claude-.../tasks/<id>.output`. The tool's instructions to Claude explicitly say to read that file "if you need a line it prints before you can go on, such as a server's ready line or port".
2. Reading the file while the command ran returned **both the stdout line and the stderr line**. stdout and stderr go to the same file.
3. On completion, the notification read `Exited with code 3`, and the result held the full output (stdout and stderr interleaved) plus `isError: true`. After exit, the output file ended with the line `[exited with code 3]`.
4. Foreground runs behave the same: stdout and stderr are combined, and a non-zero exit is shown as `Exit code 3` (an error).

Consequences:
- **Claude can read the startup URL early** (by reading the output file).
- **The completion notification includes stdout and the exit code.** Polling is not needed.
- But Claude cannot see stdout and stderr separately. Separation only matters to scripts and pipes that call qry.

## 3. Best channel for the URL

| Channel | Pros | Cons |
| - | - | - |
| stderr | Keeps stdout as pure JSON (`qry ... \| jq` works). Same convention as `gh` | Mixed into the result for Claude Code, but that is harmless |
| stdout | Easiest for an agent to spot | Mixes with the answer JSON and breaks machine parsing |
| file | Readable separately | Needs an extra path, and the agent has to know to read it. Low value since Claude can already read the output file |

**Recommendation**: print human-facing messages such as the URL **to stderr** (prefix the line so it is easy to grep, e.g. `qry: open http://127.0.0.1:PORT/...`), and write only the JSON answer to stdout. qry should also try to open the browser itself (`open` / `xdg-open` / `rundll32`), and fall back to telling the user to open the URL by hand if that fails. Claude Code itself does not open URLs (except through MCP elicitation's URL mode).

## 4. Patterns in comparable tools

### gh auth login --web

Source: [cli/cli internal/authflow/flow.go](https://github.com/cli/cli/blob/trunk/internal/authflow/flow.go)

- Prints the one-time code and the URL to **`IO.ErrOut` (stderr)**.
- Interactive: `Press Enter to open <url> in your browser...`. Non-interactive: `to continue in your web browser: <url>`.
- If the browser fails to open, it prints `Failed opening a web browser at <url> ... Please try entering the URL in your browser manually` and keeps going.

### MCP elicitation

Sources: [MCP spec – Elicitation](https://modelcontextprotocol.io/specification/draft/client/elicitation), [Claude Code – Respond to MCP elicitation requests](https://code.claude.com/docs/en/mcp#respond-to-mcp-elicitation-requests)

- Two modes: **form** (the client renders a form from a flat JSON Schema; the data passes through the client) and **URL** (sends the user to an external URL; the data does not pass through the client; added in spec `2025-11-25`).
- Responses use the three-way `accept` / `decline` / `cancel` model. This maps well onto qry's submit/cancel exit codes.
- In URL mode, `accept` only means the user consented to open the URL. Completion is checked by the server, which "may need to block until the request is fulfilled".
- Claude Code: form mode shows a dialog in the terminal. URL mode asks whether to open the link in the browser. It declares `elicitation: {form: {}, url: {}}` for user-configured stdio/http/sse/ws servers (v2.1.287+).
- MCP tool call limits in Claude Code: `MCP_TOOL_TIMEOUT` is about 28 h when unset. A call with no response or progress hits the idle timeout (30 min on stdio). Calls in the main conversation move to the background after 2 min (`CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS`). Calls in `-p` mode do not move to the background.
- Form mode's schema is limited (flat, no nesting), and `--permission-prompts none` cancels elicitations. **An MCP server that serves qry's web UI through URL mode is a possible future extension.** But that is outside the current "single-binary CLI" scope, and the Bash path is enough.

### Claude Code's built-in AskUserQuestion

Source: [Tools reference – AskUserQuestion](https://code.claude.com/docs/en/tools-reference#askuserquestion-tool-behavior)

- Multiple-choice only. It waits until answered by default. `askUserQuestionTimeout` can auto-close it. This is qry's main alternative; qry's value is in richer input forms.

## 5. Suggested design implications for qry

1. **Docs / skills should tell the agent to call qry with `run_in_background: true`.** Claude gets the URL from the output file, passes it to the user, and ends its turn or does other work. The answer comes back automatically on exit. The foreground path also falls back to auto-backgrounding at 2 min, so it is safe either way.
2. **Default qry timeout**: shorter than the unattended background limit (30 min, or 10 min for text `-p` runs), or documented together with that limit. Interactive sessions have no limit, so a `--timeout` flag is enough.
3. **stdout = JSON only, stderr = human-facing messages (URL, etc.).** Claude sees them interleaved, so don't print anything to stderr right before the JSON that could be mistaken for it.
4. Exit codes: 0 = submit, other values = cancel/timeout. Claude Code shows non-zero as an error, but the content stays visible. Including a `status` field in the JSON (`submitted` / `cancelled` / `timeout`, matching MCP's `accept`/`decline`/`cancel`) makes it robust for the agent.
5. Handle SIGTERM/SIGINT: Claude Code stops background tasks via `/tasks`, at exit, and at time limits. qry should shut its server down cleanly (and optionally emit a JSON line with `status: "cancelled"`).
6. qry should open the browser itself, and print the URL to stderr as a fallback.

## Not investigated

- How coding agents other than Claude Code (Codex CLI, Cursor, Gemini CLI, etc.) handle timeouts and background runs.
