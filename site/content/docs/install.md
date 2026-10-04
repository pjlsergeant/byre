---
title: Install
weight: 10
description: Homebrew, the install script, go install, or build from source
---

**byre is young.** Its author uses it for all of their own daily work,
and the major features are in, so the interface should be stable; but
some edges are still rough, and it's worth knowing which before you
lean on it:

- **Gemini and OpenCode are experimental.** Their login flows haven't
  been verified from a live box yet. Claude Code, Codex and Grok are the
  well-trodden agents.
- **Rootless Docker is treated as rootful Docker.** byre detects
  rootless *Podman* and handles it, but not rootless Docker, so file
  ownership there may not come out as you expect.
- **Debian-based images only.** Templates and base images must be
  Debian or Ubuntu derived (byre installs with `apt`).
- **Linux desktop extras are untested.** The `byre deliver` drag-and-drop
  launcher and pickers are verified on macOS; on Linux, use the terminal
  flows.

## Before you install

You need Docker or Podman installed and running on the host: Docker
Desktop or Podman on macOS; Docker Engine or Podman on Linux.

## Install

On macOS, with Homebrew:

```sh
brew install --cask pjlsergeant/tap/byre
```

On Linux, or on macOS without Homebrew, the install script downloads
the latest release binary and checks it against the release's
`checksums.txt`:

```sh
curl -fsSL https://raw.githubusercontent.com/pjlsergeant/byre/main/install.sh | sh
```

That check catches a corrupted download, not a compromised release:
the checksums come from the same GitHub release as the binary, so a
release is exactly as trustworthy as the GitHub account that publishes
it. Releases are not signed.

With Go 1.27.1 or newer:

```sh
go install github.com/pjlsergeant/byre/cmd/byre@latest
```

That puts `byre` in `$(go env GOPATH)/bin` -- make sure it's on your
PATH. Or build from a checkout of the repository:

```sh
go build -o ~/bin/byre ./cmd/byre
```

Check it worked:

```sh
byre version
```

Next: the [Quickstart](/docs/quickstart/).

## Pinning a version

`install.sh` installs the latest release. Two environment variables
change that:

```sh
# a specific release instead of the latest
curl -fsSL https://raw.githubusercontent.com/pjlsergeant/byre/main/install.sh | BYRE_VERSION=v1.12.0 sh

# somewhere other than /usr/local/bin (or ~/.local/bin when that is not writable)
curl -fsSL https://raw.githubusercontent.com/pjlsergeant/byre/main/install.sh | BYRE_INSTALL_DIR=~/bin sh
```

`BYRE_VERSION` is the way back if an upgrade breaks you. byre is 1.x
and a minor release may retire a config key -- always with a `CHANGES`
entry and an error message carrying the migration, never silently --
so if a new version refuses something your config relies on, pin the
last version that worked while you migrate. `byre version` prints what
you are running.

## Platform

Linux and macOS, over Docker or Podman -- rootful, plus rootless
**Podman** 4.3+, which byre detects and runs under `--userns=keep-id`.
Rootless *Docker* is not detected as rootless: byre gives it the rootful
treatment, so that is the identity story you get there. byre builds a
dev user matching your user id into the image, so the agent runs
unprivileged as you and files land owned by you. Debian-derived base
images only.
