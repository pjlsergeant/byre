---
title: Skills & templates
weight: 50
description: your toolkit, in every folder -- and how to build and share it
---

byre ships templates for go, node, and python, and agent skills for
Claude Code, Codex, and Grok, plus experimental ones for Gemini and
OpenCode; the first `byre develop` asks which you want, and that's the
setup. But the packaging system is
yours: everything the bundled packages do, a package you write can do.

## What a skill does

A **skill** is a portable bundle: the packages and files a capability
needs built into the image, the env and network endpoints it uses at
runtime, standing instructions for the agent, and any volumes it keeps
state in. (Not to be confused with **Claude Skills**, Anthropic's
format for packaged agent expertise -- byre can deliver those too,
[see MCP & Claude Skills](/docs/mcp-and-claude-skills/).) A **template** is the stack a box is built for:
base image, packages, and the network hosts it offers. Enable a skill
from the **Skills** section of `byre config`; the first run asks for a
template, and you can change it later under **Template**.

Agent skills carry the agents themselves. More than one can be enabled
in a box -- the config's `agent` key decides which one launches, and
the rest ride along with their own logins (byre's own box runs Claude
with Codex beside it as an
[independent reviewer](/docs/how-do-i/workflow/#set-up-two-agents-in-a-review-loop)).

**Enabling a skill is trusting it.** Skills ship raw Dockerfile lines
and launch hooks; installing one grants nothing, but the moment a box's
config lists it, it builds that box -- and everything it reaches is
named by `byre status`. The sharp version:
[security model](/docs/security-model/).

## Make your own

```sh
byre skill init my-tools        # scaffold ~/.byre/skills/my-tools/
byre skill validate my-tools    # strict parse + resolve check
```

Edit the `skill.toml`, enable it, develop. To start from something that
works, fork any bundled or installed skill into an editable local copy:
`byre skill fork byre/firewall my-firewall`. Templates use the same verbs
(`byre template init / fork / validate`), so
`byre template fork byre/go my-go` gives you a Go template to edit. The
cookbook covers
[running setup at launch](/docs/how-do-i/configure/#run-project-setup-automatically)
and [a template for a new stack](/docs/how-do-i/toolkit/#make-a-template-for-a-stack-byre-doesnt-ship).

## Share it

To publish, the skill needs a qualified id (`owner/name`), a version,
and the byre versions it works with, in the `[package]` table of its
`skill.toml`:

```sh
byre skill init pete/my-tools          # ~/.byre/skills/pete/my-tools/
# in its skill.toml, under [package], add:
#   version = "1.0.0"
#   requires_byre = ">=1.12.0"
cd ~/.byre/skills/pete/my-tools
byre skill pack pete/my-tools -o skill.toml   # distribution manifest
```

Host the directory anywhere https reaches, and others install it with
the command `pack` prints:

```sh
byre skill install https://.../skill.toml --digest sha256:...
```

`pack` writes a manifest with every file's hash; `install` verifies
byte-for-byte and grants nothing until a box enables the result;
`inspect <uri>` shows what you'd be trusting before anything lands.
To release from a repo checkout on another machine, `byre skill adopt
<dir>` makes that directory the local source for the id it declares,
taking precedence over an installed copy of the same skill while the
link exists.
Provenance, digest pinning, uninstall semantics, and the full authoring
contract: the [packaging reference](/docs/packaging-reference/).

Skills can also ship
[MCP servers and Claude Skills](/docs/mcp-and-claude-skills/) --
declared once, attributed, and each one can be turned off on its own.
