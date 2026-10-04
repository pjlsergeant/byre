---
title: Configuring the box
weight: 91
description: shared logins, MCP, ports, env, dotfiles, the firewall, resource caps
---

## Save my LLM credentials so I don't need to re-auth for each box?

tldr: say **y** when the first-run picker asks to use your shared login
for your agent -- or enable the agent's shared-login skill (such as
_claude-shared-auth_) in the **Skills** section of `byre config`.

By default each project logs its agent in once, inside the box, and the
login survives rebuilds. A shared login moves that to once per machine:
one login, kept in a machine-wide volume, used by every project that
opts in. For Claude, Codex and OpenCode, every new project's first run
asks: "Use your shared login for &lt;agent&gt;? (one login for every
project that opts in)". Yes enables the agent's shared-login skill for
that project, and only for it. If you then say yes to "Save these as
your default for new projects?", the next project's question defaults
to your answer, so it's one Enter to accept. To opt every project in
without being asked, enable the skill in `byre config --global`. `byre
reset` and `byre forget` never delete the shared login. See the
[security model](/docs/security-model/) for what sharing a login means.

| Agent | Shared login | How you get it |
|---|---|---|
| Claude | _claude-shared-auth_ | offered at first run |
| Codex | _codex-shared-auth_ | offered at first run |
| OpenCode | _opencode-shared-auth_ (API-key logins only) | offered at first run |
| Gemini | _gemini-shared-auth_ | not yet offered automatically; enable it by hand in **Skills** |
| Grok | _grok-shared-auth_ (a small broker shares the login, because Grok's tokens can't be shared as a file) | not yet offered automatically; enable it by hand in **Skills** |

## Enable a skill in this box?

tldr: the **Skills** section of `byre config`.

Bundled skills toggle on the spot; installed and local ones appear once
they exist on the machine. Everything a skill grants shows up in
`byre status` the moment it's enabled --
[what a skill is](/docs/skills-and-templates/).

## Add an MCP server to my agent's session?

tldr: `byre mcp add <name> <url>` -- or `byre mcp add <name> --
<command...>` for a local server; `--global` for every project.

`--bearer TOKEN_NAME` wires static-token auth: the header carries
`${TOKEN_NAME}`, filled in from the box's environment at launch, so the
config holds the variable's name and never its value. `byre mcp list`
shows the effective set, each entry attributed to the layer or skill
that declared it. `byre mcp remove` removes your own declaration, and
also turns off one a skill or layer added. The declarations are built
into the image and handed to the agent at launch -- for Claude, Codex
and OpenCode; the other agents don't receive MCP servers yet. A remote
server's host shows in `byre status` as egress. The full story:
[MCP & Claude Skills](/docs/mcp-and-claude-skills/).

## Add a package to this box -- and promote it to my template?

tldr: add it under **Packages** in `byre config`; when it belongs
everywhere, move it into your template (fork the bundled one first:
`byre template fork byre/node my-node`).

The first time you want a postgres client, it's one entry under
**Packages** in that project's `byre config`. Packages are Debian
package names, the ones `apt-get install` takes (`postgresql-client`,
not "postgres"). When it belongs everywhere you write node, fork the
bundled template into an editable local one, add the package there,
and pick `my-node` under **Template** in each project's `byre config`
-- every project on that template gets it on its next develop. For
literally everywhere, `byre config --global` puts it in your personal
baseline.

## Install a tool that isn't a Debian package?

tldr: add the install command to **Dockerfile at end** (ADVANCED in
`byre config`) -- one Dockerfile line per line, such as
`RUN npm install -g pnpm`.

**Packages** only takes Debian packages. For an npm, pip or `go install`
tool -- or anything with its own install script -- write the Dockerfile
step yourself. **Dockerfile at end** lines run at image build, after the
packages are installed, so a template's toolchain (node, python, go) is
already there; the result is cached in the image, like any other
Dockerfile step, until the line changes or you run `byre rebuild`. If
the install fetches from the network at build time, nothing extra is
needed: the firewall only governs the running box. If you want the tool
in every project, put the line in `byre config --global`, or in your own
template. The key is described in the
[Config file reference](/docs/configuration-reference/#build-built-into-the-image).

## Set my defaults so every new box starts right?

tldr: `byre config --global` -- your personal baseline, the bottom
layer of every project's cascade.

Anything a config can carry can live there: packages, mounts, skills,
env, egress. The first-run picker's favourites (template, agent, shared
login) are remembered separately, as preferences -- your most-used
answers become the pre-selected defaults -- and they appear in the same
editor under ONBOARDING FAVOURITES and DEFAULTS.

## Switch agents for one project?

tldr: the **Agent** section of `byre config`, then relaunch.

**Agent** decides which enabled agent skill's command launches in the
foreground. Each agent keeps its login in its own state volume, so
switching to codex for a week and back to claude costs no re-auth.

## Run a different agent just this once?

tldr: `byre develop -a codex` -- one run, nothing written.

The flag overrides the configured agent for that session exactly as if
the config said so: the agent's skill is enabled for the run (its CLI,
state volume, and egress come with it), and the next plain
`byre develop` is back on your config. A shared-login skill is never
added by the flag -- only your saved config enables one. `byre status`
shows the running box's agent and names the override. It works for a
fresh worktree too: `byre worktree fix-thing -a codex` passes it to the
new session -- but only in a project you've already set up; in a repo
that has never been developed byre refuses the flag rather than quietly
configuring the project from it.

## Expose a port to see the box's dev server?

tldr: the **Ports** section of `byre config`.

Published ports bind `127.0.0.1` by default -- your browser reaches the
box, your LAN doesn't; opening a wider interface is an explicit choice
you make on the port's row. Every published port shows in
`byre status`.

## Pass env vars into the box?

tldr: the **Env vars** section of `byre config` -- source `value` for
plain settings (built into the image, so never secrets), `env:` or
`git:` to pass host values at launch, `credential` for an encrypted
value stored with the project.

Each row on the **Env vars** screen has a **Source**:

- `value` -- a literal, **built into the image**: `docker history` shows
  it and it outlives `byre reset`, so it's for configuration, not
  secrets.
- `env:HOST_VAR` passes a host environment variable at launch, `git:`
  reads a git config key (`git:user.email`), `tz:` passes your timezone,
  and `cwd:` passes the host directory your `/workspace` comes from.
  These resolve at every launch and never land in the image; each one
  is listed in `byre status`.
- `credential` -- the value itself, stored encrypted in the config and
  unlocked at launch with a passphrase. Use it when the value should
  live with the project rather than in your host environment; see the
  next recipe.
- `disabled` -- turns off a variable a template, layer or skill added.

Your git identity, `TERM` and `TZ` already pass through by default.
Changing a row's source moves the entry rather than leaving a copy
behind. Names starting with `BYRE_` are refused: byre uses them to run
its own launch machinery. To set one anyway, add `-e BYRE_X=...` to
**Docker run flags** (ADVANCED).

## Use my API key instead of an agent login?

tldr: in `byre config` → **Env vars**, add the key with source `env:` so
your host's value passes in at launch -- or `byre credentials set KEY`
to store it encrypted with the project. Never source `value`, which
builds it into the image.

The agents' own logins are still the better default: the login lands in
the agent's state volume, per project, and a shared login makes one
login serve every box. But where an API key is the workflow, an `env:`
row keeps it out of the image, reads it fresh at every launch, and
shows as a named grant in `byre status`.

If the key should belong to the project rather than to your host
environment, store it as a **project credential**:
`byre credentials set OPENAI_API_KEY` (or pick source `credential` on
the **Env vars** screen) encrypts it into the config, and byre asks for
the passphrase at launch.

- **Typing the value.** The prompt is masked and single-line. On the
  **Env vars** screen, `^e` opens a multi-line draft instead -- it is
  **not masked**, so byre warns before showing it. Paste with your
  terminal's own paste (bracketed paste), not Ctrl-V, and check the line
  endings: terminals can change them on paste, and byre stores exactly
  the bytes it receives.
- **The first credential in a config file needs a terminal**, because
  that is when byre creates the file's key and asks you to choose its
  passphrase. After that, a value can come from a pipe:
  `printf %s "$TOKEN" | byre credentials set KEY` (one trailing newline
  is dropped from piped input). For a whole file delivered as a file,
  use `byre credentials set KEY --file < path`: inside the box, `KEY`
  then holds the path of a file with those exact bytes. Add
  `--layer NAME` to store it in a shared layer instead of the project.
- **At launch** byre asks for one passphrase per config file that holds
  credentials, and the launch stops if one can't be unlocked.
  `byre develop --credentials=skip` launches without them, deliberately.
- **Changing the passphrase**: `byre credentials rekey`.
- **Forgotten passphrase**: the stored values can't be recovered. Run
  `byre credentials unset KEY` for each credential in that file, open the
  file in your editor and delete its `[credentials]` section, then
  `byre credentials set` each value again -- byre creates a new key and
  asks for a new passphrase.

## Use Podman instead of Docker?

tldr: nothing -- byre uses Docker if it's installed and Podman otherwise;
to force one, set **Engine** in `byre config`.

Set **Engine** per project, or in `byre config --global` for every
project. Rootful and rootless both work; rootless Podman 4.3+ runs
under `--userns=keep-id` so files still land owned by you. Everything
else -- volumes, images, status -- reads the same on either engine.

## Mount other folders from the host?

tldr: the **Extra mounts** section of `byre config`.

Each mount is a host path, an in-box path, and a read-only/read-write
choice (read-only is the default); every mount shows up in `byre
status` under "Host mounts".

## Bring my dotfiles and shell setup into every box?

tldr: mount only the files the agent needs, read-only, under **Extra
mounts** in `byre config --global` -- and leave out anything holding a
token or key.

Dotfiles are where tokens hide: `~/.netrc`, `~/.config/gh/hosts.yml`, a
shell rc that exports an API key. Anything you mount, the agent can
read and send wherever the network reaches, so a whole-home or
whole-dotfiles mount hands it all of them. Mount the specific files
that make the box comfortable -- a prompt theme, an editor config --
and nothing else.

A home-relative host path (`~/.config/starship.toml`) suggests the
matching `/home/dev/...` target automatically. Symlinks into a dotfiles
repo work -- byre reads through them.

Mounting is the only way to do this. **Build files** (ADVANCED) can't:
their sources must be inside the project -- absolute paths, `..`, and
links out of the project are refused -- so a config can never name a
file in your home directory. To build a dotfile into the image rather
than mount it, the file has to live in the project.

## Give my agent standing instructions in every box?

tldr: the **Instructions** section of `byre config` (or
`byre context add`).

Write the prose, save, quit. Where you write it sets the reach:
`byre config --global` reaches every box on the machine, a shared layer
(`byre config --layer <name>`) reaches every project that extends it,
and the project's own `byre config` reaches just that project. A
nearer instruction with the same name replaces an inherited one, and
the **Instructions** screen's "Remove in this project" (or `byre
context remove <name>`) turns one off; `byre context list` shows what's
in effect and whether your agent receives it.

**How it reaches the agent.** At image build, byre composes one text --
byre's own notes about the box, each enabled skill's guidance, then your
instructions -- and builds it into the image at
`/etc/byre/agent-context.md`. At launch, the agent's command hands that
text to the session through the agent's own mechanism:

| Agent | Mechanism |
|---|---|
| Claude | `--append-system-prompt-file` (appended to the system prompt) |
| Codex | `developer_instructions` config (a developer-role message) |
| Grok | `--append-system-prompt` (session rules) |
| Gemini | a byre-owned context directory in its memory discovery |
| OpenCode | an `instructions` entry in its injected config |

Every mechanism *appends* -- the agent's built-in behaviour and anything
the project or you set up natively stay intact. byre never writes into
the agent's own files: your `~/.claude/CLAUDE.md` (and every agent's
equivalent) is yours, inside the box as outside, and the repo's own
`CLAUDE.md`/`AGENTS.md` load exactly as the agent normally loads them,
on top. An agent without such a mechanism doesn't receive the text --
`byre status` and `byre context list` say so.

Long documents can stay your own file: `byre context add conventions
--file ~/notes/agent-conventions.md` reads it at each rebuild. That file
stays on this machine -- only inline text travels in a preset. Because
the config lives outside the project, the boxed agent can't rewrite its
own standing orders -- unlike a repo's `CLAUDE.md`, which the agent can
edit. (The one exception is deliberate: `byre develop --self-edit`
hands the box its own project config, instructions included.)

A skill can carry instructions too, in its own `[context]` table --
the right home when the prose should travel with a tool (it's how
byre's own dev box keeps its diary and review habits). The stored form
of your instructions is in the
[Config file reference](/docs/configuration-reference/#agent-session-wiring).

## Stop re-downloading dependencies on every rebuild?

tldr: in `byre config`, under ADVANCED → **Volumes**, add a volume with
role `cache` on the dependency directory.

Templates ship the obvious ones (`node_modules` for node); add your own
for anything you can regenerate that's slow to fetch. Cache volumes
survive rebuilds and relaunches, and losing one only costs a
re-download. [Volumes & state](/docs/volumes-and-state/) has the model.

## Run project setup automatically?

tldr: setup that belongs in the image goes in **Dockerfile at end**
(ADVANCED in `byre config`); setup that must run at every launch is a
small skill's hook script.

**Dockerfile at end** lines run at image build and are cached like any
Dockerfile step -- the right home for installs and fetches that
shouldn't repeat every session (see
[installing a tool that isn't a Debian package](#install-a-tool-that-isnt-a-debian-package)).

For something that must happen when the box starts, write a small skill
whose `[build] files` places a script in `/etc/byre/firstrun.d/`. The
launcher runs every script there at **every launch**, as the dev user,
before the agent starts -- the box is a fresh container each time, so a
step that should happen only once has to check for its own earlier
result (a marker file in a state volume, say). There is a second
directory, `/etc/byre/env.d/`, but it is only for setting environment
variables for the agent: its scripts are sourced into the launcher and
must do nothing else. There's deliberately no launch hook in the
config itself -- launch behaviour belongs to a skill, so it's
attributable. [Write my own skill](/docs/how-do-i/toolkit/#write-my-own-skill)
has the start.

## Cap the box's CPU or RAM?

tldr: in `byre config`, under ADVANCED, add `--cpus=2` and `--memory=4g`
to **Docker run flags**, one per line.

**Docker run flags** are passed straight to `docker run`, after byre's
own flags, so yours win over byre's -- except the labels byre uses to
find its boxes, which it always adds last. byre never interprets them;
`byre status` qualifies the claims they could affect. Flags that change
the user (`--user`, `--userns`) break the way byre makes files land
owned by you, and aren't supported.

## Restrict network access?

tldr: enable the _firewall_ skill in `byre config`, then pick what to
open under **Egress**.

<!-- demo-placeholder: firewall-enable -->

By default byre doesn't restrict network access. The _firewall_ skill
switches that to deny-by-default: your box starts but runs nothing
while a short-lived helper container joins its network, installs the
allowlist rules and checks them. Only then does the agent launch --
and if any of that fails, the box exits rather than running open.

Under **Egress** you choose what to open:

- **Your agent's own endpoints** open automatically -- the agent can't
  work without them -- and so do those of any other enabled skill or
  MCP server that needs them to function.
- **Offered hosts** are suggested but start closed, including your
  template's package registries (the Go template offers
  `proxy.golang.org`; node offers `registry.npmjs.org`). Open the ones
  you need, then relaunch.
- **Any other host**: add an entry, `host` or `host:port`. The port
  defaults to 443.

The firewall skill also installs `curl` and `dig`, so you (or the agent,
in `byre shell`) can check what's reachable: `curl -sS --max-time 5
https://example.com` fails fast on a blocked host instead of hanging.

One limit worth knowing: a hostname is pinned to the addresses it
resolved to at launch, so on DNS that rotates (CDNs, some cloud
resolvers) a granted host can start failing -- closed, never open --
until a relaunch looks it up again. Details in the
[security model](/docs/security-model/#the-firewalls-allowlist-is-an-ip-snapshot).

Just want to block telemetry, not the internet? The _firewall-open_
skill keeps the network open and drops only the hosts you block: under
**Egress**, add `!statsig.anthropic.com`, or choose "Remove in this
project" on a host a skill added. The same `!host` entries also close
hosts under the full firewall, including ones a skill opens. Blocking
works on addresses, so another host that shares an address with a
blocked one is blocked too.

## Run other Docker containers from inside the byre environment?

tldr: enable the _docker-host_ skill in `byre config`.

The skill installs the Docker CLI (plus compose and buildx) in the box
and mounts the host daemon's socket. Be clear about what that grants:
anything that can run Docker on the host has effective root on the
host, and `byre status` warns about it for as long as the skill is
enabled.
[docs/DOCKER-HOST.md](https://github.com/pjlsergeant/byre/blob/main/docs/DOCKER-HOST.md)
covers what the grant really means and when to prefer something
narrower. A separate Docker or Podman daemon running inside the box
(granting nothing on the host) isn't supported.

## Get the coding agent to edit its own byre config?

tldr: `byre develop --self-edit` -- the box gets its own config mounted,
and changes are shown on exit.

`byre develop --self-edit` mounts this project's byre store read-write
at `/home/dev/.byre-self`, and gives the agent a guide to editing it.
That is a real widening of trust: the agent can change what the NEXT
launch of this box gets -- add host mounts, Docker run flags, Dockerfile
lines, skills, network access -- and nothing stops it except you reading
the summary byre prints when the session ends. Use it for a session
where that is the job, not as your everyday mode. Shared layers and
your global defaults aren't mounted, so a self-edit agent can't change
other projects.
