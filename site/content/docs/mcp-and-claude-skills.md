---
title: MCP & Claude Skills
weight: 53
description: give your agent tools and skills, once, in every session
---

Your agent gets better with tools and packaged expertise. **MCP
servers** (Model Context Protocol) are programs or web services that
give an agent extra tools -- your issue tracker, GitHub, a database.
**Claude Skills** are Anthropic's format for packaged instructions and
scripts that Claude loads on demand. byre's job is to make both
**declare-once**: say it a single time, and every session of the box --
every rebuild, every worktree -- comes up with it already wired and
attributed.

Which agents receive them:

| Agent | MCP servers | Claude Skills |
|---|---|---|
| Claude | yes | yes |
| Codex | yes | -- |
| OpenCode | yes | -- |
| Gemini, Grok | not yet | -- |

When the agent doesn't receive them, `byre status` says so: the
declarations are still built into the image, at a fixed path, for you
to wire up yourself.

## MCP servers

```sh
byre mcp add tracker https://mcp.example.com/ --bearer TRACKER_TOKEN
byre mcp add github -- github-mcp-server stdio
```

A server is a URL (remote) or a command (run in the box). A command
server's program has to be installed in the box -- byre runs it, it
doesn't install it -- so `github-mcp-server` above needs adding to the
image first (see the example below). `--global` declares a server for
every project. `byre mcp list` shows the effective set: what you
declared, what your enabled skills contributed, and where each came
from. `byre mcp remove <name>` deletes your own declaration, or turns
off one a skill or layer added. A remote server's host shows in
`byre status` as network access, and opens through the firewall
automatically.

### Authenticating a server

Declarations carry env var *names*, never token values -- the
declaration is built into the image, and secrets don't belong there.
The value arrives at launch, from the box's environment:
`--bearer TRACKER_TOKEN` sends
`Authorization: Bearer <whatever $TRACKER_TOKEN is in the box>`.
Getting the token *into* the box is a separate, visible step -- an
**Env vars** row in `byre config` that passes it from your host
environment, or a project credential
([recipe](/docs/how-do-i/configure/#use-my-api-key-instead-of-an-agent-login)).
Command servers work the same way: `--env NAMES` declares the variables
the program reads.

Servers that use an OAuth login instead of a token work with Claude:
it runs the login itself -- open `/mcp` in the session and log in to
the server from there. The login is kept with the project (not shared
with your other projects, even with a shared login), so it lasts across
launches. If the firewall is on and the login uses a
second host, add it with `--egress`. With the other agents, byre's
support is static tokens as above.

### A complete example: GitHub's MCP server

1. **Install it in the box.** `github-mcp-server` isn't a Debian
   package, so add the install to **Dockerfile at end** (ADVANCED in
   `byre config`) -- for example a `RUN` line that downloads the release
   binary for Linux into `/usr/local/bin`
   ([installing a tool that isn't a Debian package](/docs/how-do-i/configure/#install-a-tool-that-isnt-a-debian-package)).
2. **Get the token in.** In `byre config` → **Env vars**, add
   `GITHUB_PERSONAL_ACCESS_TOKEN` with source `env:` (from your host's
   environment), or run `byre credentials set GITHUB_PERSONAL_ACCESS_TOKEN`
   to store it encrypted with the project.
3. **Declare it.**
   `byre mcp add github --env GITHUB_PERSONAL_ACCESS_TOKEN -- github-mcp-server stdio`
4. **Relaunch.** `byre develop`; if the firewall is on, open
   `api.github.com` under **Egress**.
5. **Check.** `byre mcp list` shows `github` as declared by your config;
   inside the session, the agent's own MCP listing (`/mcp` in Claude)
   shows it connected.

## Claude Skills

```sh
byre claude-skill add ~/claude-skills/tdd-loop
```

A Claude Skill is a directory with a `SKILL.md` at its root. Declare it
once and it loads in every Claude session as `/tdd-loop` -- no per-box
setup, no copying into the project. `--global` shares it across
projects; `byre claude-skill list` shows the effective set with the same
attribution as MCP. Claude Skills you build *inside* the box win over
byre-delivered ones of the same name -- your working copy takes
precedence while you iterate on it.

## Where declarations live

Both live in the config, so choosing the scope is one decision: this
project, your global defaults, or a shared
[layer](/docs/how-do-i/toolkit/#share-one-config-baseline-across-many-projects).
byre skills you enable can ship their own declarations, and you can turn
any single one off without disabling the skill. The exact fields --
header templates, how removal works across layers -- are in the
[packaging reference](/docs/packaging-reference/#mcp-and-claude-skills-wiring).
