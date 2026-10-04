---
title: What's boxed, what isn't
weight: 80
description: what the box can reach, what it can't, and what byre is not
---

- **Boxed:** your host filesystem, environment, and credentials. The agent
  sees only what you mount or pass in. By default byre passes in just
  your git name and email, `TERM`, and your timezone; everything else
  is a row you add, and `byre status` lists it.
- **Not boxed, by design:** the network (open by default -- enable the
  default-deny firewall skill to close it) and the project itself (mounted
  read-write -- it's the agent's job to edit it).
- **The project comes back out.** Whatever the agent leaves in the
  project runs on your machine later if your tools run it: a git hook,
  an `.envrc`, a build script. Treat a tree an agent has worked in as
  its output -- see
  [what comes out of the box](/docs/security-model/#what-comes-out-of-the-box-may-be-executable).
- **Not a security product:** a container is not a microVM. If you need
  the strongest isolation story, use one. byre is meant to protect you
  from over-eager and reckless agents, not from state-sponsored malware.
- **Locked against the agent, not against you:** every protection is
  one config edit away from off, and a skill can widen the box as far as
  you like -- deliberately. What byre promises is that `byre status`
  always shows you how far.

The full [security model](/docs/security-model/): the threat model, what
the box can and can't reach, and the specific facts worth knowing.
