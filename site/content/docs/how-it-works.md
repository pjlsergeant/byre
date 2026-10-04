---
title: How it works
weight: 25
description: config in, Dockerfile out, container up -- every step a file you can read
params:
  reference: true
---

byre is a layer over the Docker or Podman you already run. There is no
daemon and no background service: everything byre keeps is a file under
`~/.byre` or an image or volume on your engine named `byre-...`. Every
launch is the same four steps, and every step's output can be inspected.

## The pipeline

1. **Resolve config.** The [cascade](/docs/configuration-reference/) --
   your defaults, the template, any shared layers, the project -- merges
   into one config, and your enabled skills add theirs.
2. **Generate a Dockerfile.** Deterministically: the same config always
   produces byte-identical output, written to
   `~/.byre/projects/<id>/context/Dockerfile.generated` beside the files
   it copies in, and printed any time by `byre dockerfile`. Blocks
   appear in a fixed, cache-friendly order:
   1. `FROM` your base image;
   2. your **Dockerfile at start** lines;
   3. byre's core block, the same for every project on that base: the
      dev user, byre's launcher;
   4. each enabled skill's packages, then each skill's files and
      Dockerfile lines;
   5. the agent's launch command and instructions, and the MCP servers
      and Claude Skills you declared;
   6. the project block: your env values, build files, packages (the
      template's, your layers' and the project's), then your
      **Dockerfile at end** lines;
   7. a short security guard, where byre copies its own launcher and
      enforcement files again after your block (in Docker the last write
      to a path wins, so a build file aimed at one of those paths can't
      leave its content there), then the switch to the dev user.

   So projects on the same base share byre's core layers in Docker's
   cache, and projects with the same skills share those too. The guard
   is narrow on purpose: it covers build files, inside the image. A raw
   Dockerfile line or a runtime mount over the same path is answered by
   byre [saying so](/docs/security-model/#a-mount-over-byres-own-paths-wins-at-runtime),
   not by a guard that would have to out-guess your own `RUN` line.
3. **Build.** Plain `docker build`. byre has no caching layer of its
   own: an unchanged config is a full cache hit; a change rebuilds only
   from the changed instruction onward. `byre rebuild` (`--no-cache`) is
   the deliberate way to pull fresh upstream versions.
4. **Run.** `docker run --rm -it`, in the foreground -- see the exact
   command with `byre dockerrun`. The container is thrown away when the
   session ends; what persists is the image and the
   [named volumes](/docs/volumes-and-state/). byre finds its sessions by
   container labels, not guessed names, and `develop` runs one session
   per directory ([worktrees](/docs/worktrees/) are the way to run
   several).

## The dev identity

The image builds in a `dev` user matching your UID/GID, so the agent
runs unprivileged and every file it writes into the mounted project
lands owned by *you* -- no root-owned droppings, no chown pass.
(Rootless Podman gets the same result through a generic id plus a user
namespace mapping.) The build uses root only where builds must; the
session switches to `dev` before anything runs.

## Nothing is hidden

- `byre status` -- what the box can reach, each item attributed to the
  setting or skill that granted it. While a box is running, the rows
  about what it can reach describe what that box was started with,
  read from a record byre writes at launch; with no box running, they
  describe your current config.
- `byre dockerfile` -- the exact image definition.
- `byre dockerrun` -- the exact run command.
- `byre ejectfirewall` -- the firewall's outside-the-box step, as a
  standalone script.

Together with the build context above, those are also the way out:
the day you stop wanting byre, you build that directory with plain
Docker and run the printed command
([how](/docs/how-do-i/recovery/#stop-using-byre)). The deeper design --
block ordering, engine handling, project identity -- is in
[docs/ARCHITECTURE.md](https://github.com/pjlsergeant/byre/blob/main/docs/ARCHITECTURE.md),
written for contributors.
