# Ejecting

byre is a layer over Docker; leaving takes a copy of one directory, a
`docker build`, and the run command byre prints.

**1. Run `byre develop` once,** so the build context is current. Every
develop writes it to `~/.byre/projects/<id>/context/` (`byre status`
shows the id): the generated Dockerfile, `Dockerfile.generated`, plus
every file it copies in -- byre's launcher and credential receiver, the
environment shim for login shells, your skills' files, the agent's
launch script and instructions, and the MCP and Claude Skills sets.
`byre dockerfile` prints the same Dockerfile, but not the files, so the
directory is what you need.

**2. Copy it out and save the run command** while byre is still
installed (`byre forget` deletes the directory):

```sh
cp -R ~/.byre/projects/<id>/context ~/my-box
byre dockerrun > ~/my-box/run.sh   # the exact run command: mounts, env, volumes, ports, flags
```

**3. Build the image under the name the run command uses** -- its last
argument, `byre-<id>-u<uid>-g<gid>` -- with the same user and group ids
as build arguments, so files the agent writes land owned by you:

```sh
cd ~/my-box
docker build -f Dockerfile.generated \
  --build-arg BYRE_UID=<uid> --build-arg BYRE_GID=<gid> \
  -t byre-<id>-u<uid>-g<gid> .
sh run.sh
```

Nothing in the image or the run command needs byre to exist -- with two
exceptions.

**The exceptions are the two things byre does from OUTSIDE the box at
launch.** Both make the box stop without them, so the printed command
carries the wait and the run stops at it rather than starting subtly
wrong.

**The firewall.** Its rules are applied from outside the box at launch,
so no Dockerfile or run command can carry them -- and a firewalled image
refuses to start without byre's ready signal (it exits rather than
running with an open network). Two ways out:

```sh
# in the project directory, alongside step 2:
byre ejectfirewall > ~/my-box/firewall.sh   # the step byre runs, as a script

cd ~/my-box
sh run.sh                    # starts the box, in the foreground...
# ...so from a second terminal, within ~30s:
sh ~/my-box/firewall.sh <container>
```

`<container>` is the `--name` in the command `byre dockerrun` printed
(also in `run.sh`); it differs per worktree, so read it from there
rather than guessing. You can also `chmod +x firewall.sh` and run it
directly. The other way out: turn the firewall skill off, run
`byre develop` again, eject that, and bring your own firewall.

**Credentials.** A project with project credentials has byre decrypt
them on the host and hand them into the started box, which no run
command can do. The printed command carries the wait -- the
`BYRE_CRED_EXPECT` variable and the `/run/byre` tmpfs the values land on
-- so an ejected box waits and then exits instead of running without the
values its config declares. There is no eject for the delivery itself:
it needs the passphrase, and that is `byre develop`. To run without
byre, delete the `-e BYRE_CRED_EXPECT=...` and the `/run/byre` tmpfs
from `run.sh`, and pass the values another way (`-e KEY=...`, say). If
byre cannot read a declared credential at all (a name byre keeps for
itself, an unreadable `[credentials]` section), `byre dockerrun` prints
no command and says why: without the wait the line would launch a box
that declares credentials and waits for none. `byre develop` refuses the
same config.
