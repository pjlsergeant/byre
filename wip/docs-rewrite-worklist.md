# byre docs rewrite worklist

Audit of every user-facing doc, 2026-10-04, ranked for a hand rewrite that
leads with developer experience. Order of work: fix what's wrong today,
make the decisions every page depends on, then rewrite in phase order.
Delete this file when the rewrite ships.

**Sources:**

- Opus ×3, each a separate pass:
  - README and the whole site
  - `docs/`, CLI help and the docs byre places inside the box
  - recent features vs the docs
- Codex, Grok and Mimo, briefed independently
- Zai couldn't take part (quota exhausted until 2026-10-06)

Raw reviews are in `~/scratch/docs-audit-20261004/`.

Flagged-by key, used in each entry's heading: O = Opus, C = Codex, G = Grok, M = Mimo.

Severity is the bold word on each entry's heading line: **Rewrite**, **Heavy**,
**Light**, **Fine** or **NEW** (a page that doesn't exist yet).

---

## The lens: the developer-experience shortlist

The table shows where a new reader first meets each item today.

| # | Win | Where a new reader first meets it today |
|---|---|---|
| 1 | Credentials and agent logins: log in once, the login survives rebuilds, shared login per agent, `env_from_host`, and `byre credentials` delivered into a tmpfs | One clause at README:28. There is no dedicated page, and the feature goes by five names. **No user page explains why doing this yourself is hard**: that material lives only in AGENT-CREDENTIAL-MECHANICS.md, a developer doc. `byre credentials` isn't mentioned in the README, on the landing page or in the quickstart. |
| 2 | Clipboard + deliver/grab: screenshot → `byre deliver` → Ctrl-V → the box path comes back on your clipboard, quoted so it pastes safely. Also a live clipboard indicator, dragging a file onto the window, the Dock app and Finder Quick Action, and `ssh://` targets | README:133 has it as a single word. The first real explanation is README question 9 of 26. **It's absent from the landing page, the quickstart and why-not.** The full treatment is in GitHub-only `docs/DELIVER.md`. Nothing on the site mentions the live indicator or the paste-safe quoting. |
| 3 | `byre worktree` gives you a parallel agent in its own box | README question 3, not on the landing page. The worktrees page's first command fails on a fresh machine. |
| 4 | A familiar environment in every new project | README:43 is the best sentence on it. The pieces that make it work (`config --global`, `skip_questions`, `seed_prefs`, machine volumes) appear only in reference pages. |
| 5 | Configure once, with the config editor, layers and skills | This is the **only** item actually sold, on both the README and the landing page. Even there, the sample is framed as "GRANTS -- what this box can reach", and the page about the editor describes a screen that doesn't exist. |
| 6 | An easy exit to plain Docker | README question 25. **The documented exit doesn't build** (see below). |

Every artifact shown on the pages meant to win people over is about exposure:

- the `exposure:` lines
- the GRANTS heading
- the `byre status` dump
- the quickstart ending on "the contract you just signed"

The quality-of-life claims are prose with nothing shown to back them up.

---

## Wrong today: fix before anything else

All of these were checked against the code. Most are one-line fixes.

- **Eject doesn't build.**
  - README, `how-do-i/recovery.md:92-97`, `why-not.md:17`, `how-it-works.md` and `docs/EJECTING.md:3-10` all say `byre dockerfile` + `byre dockerrun` is "the whole exit".
  - The generated Dockerfile COPYs these files from `~/.byre/projects/<id>/context/` (`internal/gen/gen.go:236-328`):
    - `byre-launch`
    - the credential receiver
    - profile env
    - `mcp.json`
    - the agent files
  - `byre dockerfile` writes none of those files.
  - recovery.md and the `ejectfirewall` help also still say the firewall is the *only* exception. Credentials are a second one.
- **The forgotten-passphrase remedy doesn't work.** `security-model.md:123-126` says to unset each row and set it again. But `credentials unset` removes only the row (`credentialscmd.go:656`). The identity block stays, so the next `set` reuses the key the forgotten passphrase protects. No command replaces the key itself.
- **A site command is broken.** `skills-and-templates.md:43`'s `byre skill fork byre/go my-go` exits 1 ("is a template; use byre template fork"). The same page's walkthrough packs `pete/my-tools` without the qualified id, version and `requires_byre` that `pack` requires (`internal/packages/pack.go:38`).
- **"First-run" hooks run at every launch.** `configure.md:249` says `firstrun.d` is first-run only, but the launcher runs it at every launch (`launcher.sh:404`). The same recipe points general setup at `env.d`, which may only change the environment and leave nothing else behind (ADR 0028).
- **The worktrees page's first command fails.** `byre worktree fix-flaky-tests` refuses until `worktree_base` or `--path` is set (`worktree.go:77`). The page presents that setting as a later preference.
- **"Every session comes up wired" for MCP** (`mcp-and-claude-skills.md:9`) is false for Gemini and Grok. Only claude, codex and opencode inject MCP, and only claude gets Claude Skills.
- **Two help texts are wrong.**
  - `byre config --help` says raw fields "are shown, not edited", but the editor edits them (`configui/textblock.go`).
  - Root help says "Run byre in the project directory", but bare `byre` is a usage error.
- **`byre shell` doesn't see "the same env the agent launched with"** (`workflow.md:39`). It lacks the project credentials the launcher exports.
- **Credential prose predates `byre credentials`.**
  - `configuration-reference.md:148-151`: "credentials belong to the agents' own login flows".
  - `security-model.md:37-43`: "the one exception is the Claude setup-token". There are five shared-auth skills.
  - `security-model.md:167-169`.
  - `recovery.md:132`: "byre never puts a credential in a box itself".
- **The cookbook index is missing three shipped recipes:** run a different agent just this once, get files back out (grab), and move my box to another machine. Two of them are DX shortlist items.
- **The config-reference contradicts itself on `template`.** Line 54 says "project config only"; line 252 lists it as a legal favourite in `default.config`.
- **CONTRIBUTING:89 is wrong about the commands page.** It says long help text renders the page, but only the Shorts do (`commandspage.go:177`).
- **Status samples show old versions.** README:103/111 and quickstart:44/52 show `bundled v1.3.1`, and SKILLS.md shows `v0.2.0`. The binary is v1.12.0.

---

## Decide first: these choices shape every page

Each of these is currently answered two ways in the docs. Rewriting pages
before deciding will reproduce the split.

- **One name for the shared login.** Today it's "shared login", "shared auth", "shared credentials", "machine-wide credentials" (the picker) and "Shared creds" (the editor). "Credentials" also names `byre credentials`, which the glossary reserves the word for. The login needs a different word ("shared login"?) in the picker, the editor and every page.
- **Where each doc lives.** DELIVER, EJECTING, DOCKER-HOST and SKILLS are user docs that exist only on GitHub; the site summarises them and links out. Every reviewer who looked recommends making the site canonical and turning the `docs/` copies into pointers, as SECURITY.md already is.
- **What the README is for.** It's currently both the pitch and a second 26-entry cookbook. Positioning says it should be the pitch plus a short show-off subset of the cookbook. Decide what stays before rewriting either.
- **Editor-first, or TOML-first?** configuration.md:77 promises "no recipe or error message will ever send you into the files". Yet:
  - The cookbook hands out raw TOML for `run_args`, cache volumes, `dockerfile_post`, `engine` and egress closures.
  - Onboarding says "delete it there".
  - The rows exist in the editor's ADVANCED section, which no page names.
- **Version-controlling `~/.byre`.** toolkit.md:70 says `git init ~/.byre`; `~/.byre/AGENTS.md` says "do NOT git init this directory". Pick one.
- **Eject: fix the docs, or fix the product?** Either the docs explain the build context and the image tag, or `byre dockerfile` gains a way to write its context out. The second makes DX #6 true as pitched.
- **Plain words in user-facing text.**
  - Retire "chauffeur", "closure-smart", "two-stage parse", "pour", "bake", "companion", "field gate", "posture" and code names (`planFiles`).
  - GLOSSARY defines "closure" for egress only, while the help and the site use it for MCP, Claude Skills and context.

---

## The ranked list

### Phase 1: The front door (everyone reads these)

**1. Quickstart: Rewrite** (DX 1 2 3 4; O C, with G and M calling it a light edit). `site/content/docs/quickstart.md`.
Every new user lands here, and it stops before the first login.

- **Login.** "Log the agent in once" (:21-25) never says how logging in works from inside a container, or what the shared-Claude token prompt looks like.
- **Prerequisites.** None are listed:
  - Docker Desktop or Podman must be running.
  - The first build pulls a base image and takes minutes.
- **Missing explanations.**
  - It doesn't say `byre status` needs a second *host* terminal.
  - It doesn't say where the answers were saved.
  - It presents saving favourites as automatic, but that's a separate prompt that defaults to no (`onboard.go:220`).
- **No everyday convenience.** Half the page is a status dump ending "the contract you just signed". Nothing shows the first-hour wins: deliver a screenshot, change the box, quit and resume, open a worktree.
- **Missing warning.** It doesn't mention that a later launch can stop to ask for the credentials passphrase.
- **Stale wording.** The sample still says `v1.3.1`, and "Shared login" doesn't match what the picker says.

**2. README: Heavy** (DX 1–6; O C G M). `README.md`.
The page with the most readers. Of the six shortlist items it sells only #5. The rest are one-line tldrs deep in a 26-question index.

- **DX items buried or missing.** Deliver, grab, `ssh://`, worktree and eject sit at :157-250. Switching agents and `byre credentials` are missing.
- **Linux can't install from it.** "(see below for Linux)" (:14) sends readers off-site, and the brew cask is macOS-only.
- **Experimental agents look equal.** Gemini and OpenCode are presented as equals (:41), but `byre skill list` marks both EXPERIMENTAL. That breaks "declared immaturity, never discovered".
- **Undefined on first use:** TUI, egress, GRANTS, launch record. "Skills" is also ambiguous next to Claude Skills.
- **Two overstatements.** ":127 can't access your environment" ignores that git identity, TERM and TZ pass through by default. `/resume` is Claude-only.
- **Sample and tldr slips.**
  - The TUI sample skips the Base image, Engine and Seed prefs rows but reads as contiguous.
  - The Mounts tldr says "Mounts", but the editor label is "Extra mounts".
  - The Podman entry has no tldr.
  - The instructions tldr ends in a colon.
- **Voice.** "vibe-coded trash", repeated "easy", and "honest" used 9 times across the README and site. The last line links to ARCHITECTURE.md, a contributor doc.

**3. Landing page, nav, docs index: Rewrite** (DX 1–6; O C G M).
Files: `site/content/_index.md`, `site/layouts/{index.html, partials/header.html, partials/docs-nav.html, _default/list.html}`, `site/content/docs/_index.md`, `site/hugo.toml`.
The second front door. It shows the config editor and nothing else.

- **Content.** No deliver, worktree, credentials or eject. It closes with "Isolation is table stakes; the comfortable half is what nothing else has" (:75), a contrast-ad line the voice rules ban.
- **Navigation.** The header has only Docs and search, and why-not is unreachable from the nav.
- **Docs listing.**
  - The landing page's docs list sorts by weight and mixes user and reference pages.
  - The docs index (:5) calls every page "the reference" and points newcomers at ARCHITECTURE and the ADRs.
  - The generic list layout adds an empty "Reference" section to the cookbook index.
  - Articles have no previous/next links.
- **Stale config comment.** The comment in `hugo.toml:16-19` says cookbook questions are h3s. They're h2s, so the right-hand contents rail on configure.md lists about 20 questions.
- **Demo slots.** Every one is an empty placeholder. `demo.html:5` says a missing cast "renders its visible placeholder", but it renders nothing.

**4. Install: Heavy** (O C G M). `site/content/docs/install.md`.

- **The warning.** It (:7) is bold, first-person and opens with an emoji ("literally all of my work"). It names none of the real sharp edges: experimental agents, rootless Docker treated as rootful, Debian-only base images.
- **Method order.** `go install` comes first, though it needs Go 1.27.1, and brew comes third.
- **Missing steps.** No prerequisites, no `byre version` check, and no "next: Quickstart" link.
- **Related, outside this page.** The cask's `homepage` is `pjlsergeant.github.io/byre`, not getbyre.com (`.goreleaser.yaml:60`).

### Phase 2: The DX pitch (build the pages the shortlist needs)

**5. NEW: Logins & credentials** (DX 1; O C G M).
This is the #1 selling point, and no user-facing page covers it. Every reviewer asked for this page independently.

- **A per-agent table.** For each agent: login persistence; shared login offered (Claude, Codex, OpenCode) or enabled by hand (Gemini, Grok); MCP, context and Claude Skills injection; and experimental status.
- **Why doing this yourself breaks**, in plain words, drawn from AGENT-CREDENTIAL-MECHANICS.md:
  - CLIs rewrite their own `auth.json`.
  - Single-use refresh tokens race between boxes.
  - Symlinks get replaced on refresh.
- **`env_from_host`** for API keys.
- **`byre credentials`, covering:**
  - setting a value
  - the passphrase prompt at each develop
  - the piped first-set limitation
  - rekey
  - a real forgotten-passphrase recovery
- **What it absorbs.**
  - config-reference:94-137 (the keystroke guide)
  - security-model:53-126
  - the credential parts of the configure recipes
- **Changelog-only facts it should state:**
  - Credentials arrive before first-run hooks (v1.12).
  - Bash-owned names (`SECONDS`, `PS1`…) are refused.
  - Empty `env_from_host` rows trigger a warning.

**6. NEW: Deliver & grab, on the site** (DX 2; O C G M).
Absorbs `docs/DELIVER.md` and `how-do-i/workflow.md:53-110`.
An outside model judged this the strongest everyday reason for a person to use byre, yet its full documentation is GitHub-only.

- **Mostly a move.** DELIVER.md is accurate (Grok and Mimo rated it the best task doc).
- **Lead with the flow, then the details:**
  - the live clipboard-type indicator (`beat.go:152-175`)
  - quoting only when needed (`clipboard.go:35`)
  - dragging a file onto the window
  - the Dock app and Finder Quick Action
  - `ssh://` with the same interface
  - grab, which never overwrites existing files
- **Reconcile the paste keys.** workflow:63 says "Ctrl-V, not Cmd-V, for images", while the help says "Ctrl-V or Cmd-V". One sentence fixes it: Ctrl-V triggers delivery; Cmd-V pastes the returned path.
- **Structure and gaps.**
  - Separate the behaviour that's the same everywhere from macOS- and Linux-specific details.
  - The title should cover grab too.
  - `--no-clip` is undocumented.
  - "Boxes built before this feature…" (:135) is stale.
- **Fix one claim.** Remote delivery checks protocol compatibility, not "the same byre version" (workflow:101).

**7. Worktrees: Heavy** (DX 3; G C O). `site/content/docs/worktrees.md` and `how-do-i/workflow.md:9-19`.

- **Setup comes too late.** The first command fails without `worktree_base` or `--path`, so put setup first.
- **Missing:**
  - `-a` to choose the agent per worktree
  - exclusive volumes (one writer at a time)
  - the `cwd:` env source
  - finding the checkout
  - resuming a session
  - cleanup
- **Wrong emphasis.** Two-thirds of the page explains how git runs inside the box. Lead with "run two agents at once".

**8. NEW: A day with byre** (DX 1–6; O C).
The walkthrough that shows the quality-of-life claims instead of asserting them. It could be the quickstart's second half.

- **The day:** develop → log in → deliver a screenshot → grab the output → add a tool in the editor → quit and `/resume` → open a worktree for a second agent → `-a codex` just this once → back up to move the box.
- **Each step is a natural slot** for one of the parked demo casts.

**9. Configuration (the editor page): Heavy** (DX 5; O C G, with M calling it light). `site/content/docs/configuration.md`.

- **The section map doesn't match the code** (`configui/form.go:451-492`).
  - The project editor's sections are GRANTS, BUILD, EXTENDS and ADVANCED.
  - "Onboarding favourites", Worktrees and Defaults exist only in `--global`.
  - Volumes and Volume data are under ADVANCED.
- **ADVANCED is never named.** The page never mentions its rows (Run args, Build files, Dockerfile before/after), yet the cookbook depends on them.
- **Saving isn't explained.** The page never says Ctrl-S saves. Esc with unsaved changes discards them on a second press (`form.go:1184`), so a newcomer can lose their first edit.
- **"Packages" is ambiguous.** It means Debian apt names (`postgresql-client`, not "postgres"). Nothing covers npm, pip or `go install` tools since `npm_global` was removed.
- **Wrong focus in one section.** The text-editor section turns into a defence of the editor's formatting-preservation guarantees. Keep the recovery steps and move the rest to the reference.

**10. Volumes & state: Light** (DX 1 4; O C G, with M calling it fine). `site/content/docs/volumes-and-state.md`.

- **The quality-of-life story is buried.** The page is accurate and its reset/forget table is good, but "your login and history survive rebuilds" sits under "which command wipes what".
- **Table and wording fixes.**
  - Backup and rehome belong in the table.
  - "Byre never reads or copies host credentials" (:21) needs to separate ambient copying from explicit `env_from_host`.
  - Replace "which hammer", "precious" and "wedged" by naming the data that's lost.

### Phase 3: Doing things (the cookbook and recovery)

**11. Cookbook: configure: Rewrite** (DX 1 4 5; O C G M). `site/content/docs/how-do-i/configure.md`.

- **The hook recipe is wrong** (see "Wrong today").
- **TOML answers with no editor route:**
  - `run_args` :263
  - cache volume :239
  - `dockerfile_post` :249
  - `engine` :158
  - `!statsig` :296
- **The shared-login recipe (:13-29)** buries the useful availability matrix under "two-box verification gate", "field gate" and an ADR link.
- **The firewall recipe leaves gaps.**
  - It doesn't explain how to add a host that isn't offered.
  - It doesn't say port 443 is the default.
  - It doesn't say the template's own registries (Go's `proxy.golang.org`) start closed.
  - It doesn't say curl and dig come with the firewall skill.
  - "Ports your agent needs" (:285) means hosts.
- **Unhelpful answers.**
  - The function name `planFiles` leaks into the text (:180).
  - The dotfiles answer is "don't do this", with no reason given (:173).
  - Self-edit says "(of course!) some security implications" without naming them (:320).
- **Slips.** It misquotes the picker as "Save these as your default?" (:18), and the standing-instructions tldr ends in a colon (:185).
- **Missing recipe:** non-apt tools.

**12. Cookbook: recovery: Heavy, plus a NEW Troubleshooting page** (O C G). `site/content/docs/how-do-i/recovery.md`.

- **It starts with the commands that wipe things.** Readers arrive stressed and need to diagnose first.
- **The new troubleshooting page should cover:**
  - engine not running
  - exit 3 "session already live", and how to re-attach (currently only in the changelog and the refusal message)
  - a build failing on a bad package name
  - the firewall check failing the launch
  - a wedged login, without losing history (`reset` wipes history too)
  - a forgotten passphrase
- **Fixes to existing text.**
  - The eject overclaim (:92-97).
  - "never puts a credential in a box" (:132).
- **Structure.**
  - The backup section would read better as source-machine steps and destination-machine steps.
  - The closing entry sends readers to "the ADRs".

**13. Eject, moved onto the site: Heavy** (DX 6; O C. G and M rated it fine; checked, and it's broken). `docs/EJECTING.md` → a site page.

- **The opening is wrong.**
  - "Leaving is two commands" is contradicted by the exceptions listed right below it.
  - The missing build context isn't mentioned at all.
- **State together:**
  - where the build context lives
  - the build command
  - the image tag `dockerrun` expects
  - the firewall step (`chmod +x`, or `bash` the script)
  - what "drop the credential gate" means in practice
- **ADR leak.** It cites `docs/adr/0010`.

**14. Cookbook: workflow: Heavy** (DX 2 3; C O G). `site/content/docs/how-do-i/workflow.md`.

- **Material to move.** Its deliver section goes to the new Deliver & grab page.
- **Wrong claim.** The `byre shell` environment claim (:39).
- **Unhelpful recipe.** The review-loop recipe describes how byre develops itself, not how a user would set one up.

**15. Cookbook index: Light** (O C G M). `site/content/docs/how-do-i/_index.md`.

- **Missing recipes.** Add the three missing ones.
- **No drift check.** Bring the index under the tldr sync test (`TestHowDoITldrsMatchSite` doesn't check it).
- **The opening** describes the page's format instead of helping a reader choose.

**16. Cookbook: toolkit: Light** (DX 5; O C G). `site/content/docs/how-do-i/toolkit.md`.

- **Contradiction.** The `git init ~/.byre` advice (see "Decide first").
- **Omissions.**
  - The version-control list leaves out `skills/`.
  - The pack recipe omits required metadata.
  - Writing a preset isn't covered.
- **Voice and example.** The tldr is first-person, and the `byre/python my-elixir` example is odd.

### Phase 4: Words the product prints

**17. CLI help: Heavy** (O C G M). Source: `cmd/byre/main.go`, which feeds `site/content/docs/commands.md`.

- **False statements:**
  - `config`: "raw fields shown, not edited"
  - root: "Run byre in the project directory"
  - `ejectfirewall`: "the one piece"
  - `context add`: "whatever agent the box runs"
  - `reset` doesn't say machine volumes are spared.
- **A broken example.** In `credentials set`, the piped example fails on a file's first credential, because that needs a terminal (`credentialscmd.go:563`).
- **Jargon:** chauffeur, closure-smart, two-stage parse, pour, netns hook, reserved key, "this cascade's credential rows".
- **Incomplete or leaky listings.**
  - The `skill`/`template` Shorts list 5 of 9 subcommands.
  - Internal transport flags (`--boxes`, `--proto`, `--tar`) are shown to users.
- **Inconsistent conventions.**
  - `-y, --force` vs `--yes`.
  - `DIR` vs `<name>`.
  - "directory" vs "project".
  - `backup [DIR]` doesn't say that DIR is the project.
- **Examples and listings.**
  - There are almost no examples.
  - `skill list` descriptions leak "ADR 0036", "see skill.toml" and "agent-contract tier, 2026-07-17".
  - codex's description mentions a codereview skill byre no longer bundles.
  - Templates have no description.
- **The commands page.** The exit-code section is a third of the page and includes trivia about goroutine panics.

**18. Onboarding picker + editor labels: Light** (DX 1 5; O C, with M calling it fine). `internal/onboard/onboard.go` and `internal/configui/fields.go`.

- **Picker wording.**
  - "No byre.config here" (:179) is wrong: the config is never "here".
  - "Several shared-auth companions claim…" is jargon.
  - "delete it there to undo" sends the user into the files.
- **The Template and Agent prompts** don't explain what the choice controls or what `none` means.
- **Editor labels.**
  - Abbreviations break the glossary's no-abbreviation rule: "Worktree loc", "Shared creds", "Seed prefs", "Run args".
  - "Dockerfile before/after" doesn't say before or after what.
  - Help strings leak "(ADR 0017)", "!closures still bite" and "read at bake".
  - `^s` and `ctrl+s` are mixed.
- **Keep:** the `i` info screen is plain and precise.

### Phase 5: Extending byre

**19. Skills & templates: Heavy** (DX 5; O C G M). `site/content/docs/skills-and-templates.md`.

- **Broken commands.** The fork command is broken and the pack walkthrough doesn't work (see "Wrong today").
- **Wrong claim.** "Pick a template once, at first run" (:19), but Template is an editable row.
- **Broken promise.** The page promises two worked examples that aren't provided.

**20. MCP & Claude Skills: Heavy** (O C, with G calling it light and M fine). `site/content/docs/mcp-and-claude-skills.md`.

- **Overclaim.** "Every session wired" isn't true for every agent.
- **Missing prerequisite.** `github-mcp-server` must already be installed in the box, and the page doesn't say so.
- **Explanation and duplication.** MCP isn't explained on first use, and the bearer example appears twice.
- **Needs one complete example:** install → credential → declare → relaunch → verify.

**21. NEW: Skill authoring + a skill.toml field reference** (O C G).
Built from `docs/SKILLS.md` and `site/content/docs/packaging-reference.md`.

- **No field reference exists.** packaging-reference:12-15 sends authors to ARCHITECTURE.md, whose skill section points back to SKILLS.md: a loop.
- **Undocumented fields:**
  - `[agent]` and the inject vouches
  - `companion_for` and `shared_auth_for`
  - `containment`
  - `egress` / `egress_offered`
  - `sock_groups`
  - `prefs`
  - `[context]` (packaging-reference wrongly writes `[[context]]`)
  - hook order
- **SKILLS.md problems.**
  - ADR numbers throughout.
  - Maintainer detail (the dual-ship library test).
  - No minimal `skill.toml` example.
  - It overclaims the reinstall hint, which only appears when there's a `[sources]` hint.

### Phase 6: Reference and evaluator pages (lower reach, real errors)

**22. Configuration reference, and its in-box copy: Rewrite** (O C G M).
`site/content/docs/configuration-reference.md`, from which `internal/build/config-reference.md` is regenerated.

- **Contradictions and gaps.**
  - Every self-edit agent reads this page.
  - It contradicts itself about `template`.
  - Its exception lists are incomplete: `sources` is banned in templates, and the MCP/Claude Skills `!name` markers are missing from the merge rules.
- **Wrong or incomplete values.**
  - `agent` lists five values, omitting `none` and custom agents.
  - "Yours win" for `run_args` leaves out that byre's labels are appended after them (`runargs.go:177`).
- **Content to move or drop.**
  - The credential keystroke guide (:94-124) belongs on the new credentials page.
  - Stale: "never put secrets here".
  - The function name `planFiles` leaks.
  - History notes ("Before 2026-07-28").
  - An ADR link that survives into the in-box copy.
- **Structure.** Give every key the same entry format: type, default, scope, merge behaviour, example.

**23. Security model: Rewrite** (G C O M). `site/content/docs/security-model.md`.
Ranked lower under the DX lead, but evaluators read it, its credential claims are wrong, and it's the hardest page to navigate.

- **Stale and contradictory claims.**
  - The opening, "the one exception is the Claude token", is stale.
  - "byre reads no host credentials" contradicts the `env_from_host` recipe.
  - :167 contradicts :53.
  - The forgotten-passphrase remedy doesn't work.
- **Hard to navigate.**
  - 378 lines and only three h2s.
  - Its facts are bold paragraphs with no anchors, and how-it-works links to the wrong one.
  - The backup section is one wall of nine facts.
  - 11 ADR links and 13 em dashes.
- **Doctrine.** The index rule puts ADR 0051's release-authenticity residual on this page (flagged by Codex and Grok). Today it's only on Install.

**24. Why not…?: Heavy** (DX 2 3 6; C O G, with M calling it fine). `site/content/why-not.md`.

- **Focus.** Five of its eight entries argue isolation. Deliver and the per-person toolkit, the concrete wedges, are never named.
- **Two overclaims.**
  - "Prints your exit" (:17).
  - "Contains nothing that you didn't put in it" (:23) is quotable and false.
- **Dated facts.** Competitor facts were last checked 2026-07-03, and the page shows no "as of" date.

**25. How it works: Heavy** (G C, with O calling it light and M fine). `site/content/docs/how-it-works.md`.

- **The Dockerfile order it describes isn't the real one** (`gen.go:272-357`):
  - Template apt packages land in the project block.
  - Skill apt packages are hoisted.
  - The "template block" holds `dockerfile_pre`.
- **Status isn't what it says.** For a running box, status shows the launch record, not the resolved cascade.
- **Other problems.** "No hidden state" overreaches, and the `#the-contract` link points at the wrong section.

**26. What's boxed: Light** (O C G, with M calling it fine). `site/content/docs/whats-boxed.md`.

- **Missing passthrough.** It doesn't mention the git identity, TERM and TZ passthrough.
- **Missing risk.** It doesn't say the project tree runs on the host later (git hooks, `.envrc`).
- **Voice.** "Hang yourself" and the rope metaphors take up a quarter of the page.

**27. Packaging reference: Fine** (O G M). `site/content/docs/packaging-reference.md`.

- Accurate on what it covers.
- Drop the ARCHITECTURE pointer once the field reference exists.
- `pack <owner>/<name>` doesn't match the help's `<name>`.

### Phase 7: In-box docs (agents read these as instructions)

**28. ~/.byre/AGENTS.md: Heavy** (O C G M). `internal/packages/agents.md`.

- **The store map is wrong.**
  - It omits `layers/`, then says "anything not listed is plumbing, leave it alone".
  - The cascade it describes omits layers.
  - It calls templates "named, reusable config layers".
- **Stale vocabulary.**
  - It uses the retired LEGACY (the code says INVALID).
  - It lists `.legacy/` dirs that nothing creates any more.
- **Omissions.**
  - It doesn't mention credential rows.
  - There's no `byre layer` or `byre credentials`.
- **Contradiction.** The `git init` advice (see "Decide first").

**29. Self-edit note: Light** (O C G). `internal/build/self-edit.md`.

- **Wrong pointer.** It tells the agent to run `byre dockerfile`, which isn't installed in the box. Point it at `/home/dev/.byre-self/context/Dockerfile.generated` instead.
- **Wording.** Change "package → apt" to "Debian package".
- **Silent on credential rows.**

**30. Built-in skill context notes: Light** (C G O).
`internal/builtins/skills/{firewall,firewall-open,docker-host,claude-shared-auth}/context.md`.

- **firewall:**
  - "Only the agent's own API endpoints" leaves out `statsig` and egress from other skills and MCP.
  - "Nothing inside can change them" isn't true with docker-host.
  - It treats a timeout as proof that a host is blocked.
- **firewall-open:**
  - It filters by IP, so a host sharing an IP with a blocked one is blocked too.
  - It doesn't mention `!host:port`.
- **docker-host:** :28 points at `docs/DOCKER-HOST.md`, a path that doesn't exist outside byre's own repo.
- **claude-shared-auth:**
  - "Host-verified 2026-07-07" is a field note that belongs in the skill's own files, not the agent's instructions.
  - It should say "opted-in boxes".

### Phase 8: Supporting docs

**31. Glossary: Heavy** (O C G, with M calling it fine). `docs/GLOSSARY.md`.
Make the vocabulary decisions up front; the full cleanup can come later.

- **Overbroad rule.** "Never refuses a deliberate user choice" says more than P1, whose actual rule is that a refusal names the switch.
- **Definitions out of step with the code.**
  - "Host-side store" is defined as only the project dir, which is how AGENTS.md lost `layers/`.
  - Materialize still says LEGACY.
  - Template is stale.
  - Closure vs removal marker (see "Decide first").
- **Missing terms users see:** Containment, paste beat, bake, Shared creds.
- **Possible split.** Consider a short user glossary, separate from the contributor terms.

**32. Docker host: Light** (O G M, with C calling it heavy). `docs/DOCKER-HOST.md` → move to the site.

- **Leave the content alone; it's accurate.**
- **Remove internal pointers:** "see the project TODO" and the ADR references.
- **Lead with use.** Open with how to enable it and add a small Compose example.

**33. Changelog: Light** (O C G M). `CHANGES.md`.

- **Too long.** v1.12 alone is about 1,400 words. Add a one-line summary per release and a "Migration required" section.
- **Inconsistent and mixed.** The breaking-change markers aren't consistent, and internal entries are mixed in with user-facing ones.
- **Missing tag?** There's no local v1.11.0 tag, though the changelog has the entry. Worth checking on your side.

**34. Contributing: Light** (O C, with G calling it fine). `CONTRIBUTING.md`.

- **Wrong claim.** :89 says long help text renders the commands page; only the Shorts do.
- **Missing steps.** No build, test or site-preview instructions.
- **Barrier (Codex).** "Ask several agents to confirm a bug" discourages reports. Lead with how to report.

**35. Adding new LLMs: Light** (O; C wants a rewrite; G and M call it fine). `docs/ADDING-NEW-LLMS.md`.

- **Wrong place.** It's a contributor doc sitting in user-facing `docs/`, and nothing user-facing links to it.
- **Wrong content (Codex).** It's mostly a Grok credential-research playbook, not a guide to adding an agent.
- **Naming.** The filename says LLM; the glossary says agent.

**36. Security policy: Fine** (O C G M). `docs/SECURITY.md`.

- A correct pointer.
- Make the reporting address a link.

---

## Cross-cutting

- **User docs live in two places.** The site summarises; GitHub `docs/` holds the substance for deliver, eject, docker-host and skill authoring. The copies have already drifted (the eject exceptions, the reinstall hint).
- **Three "how do I" surfaces:** README tldrs, the site cookbook and `docs/`. The cookbook index is the one that loses entries.
- **User-facing docs send readers to contributor material:**
  - packaging-reference and README → ARCHITECTURE.md
  - DOCKER-HOST → TODO
  - recovery → "the ADRs"
  - comments in bundled `skill.toml` files (which users are told to read) → AGENT-CREDENTIAL-MECHANICS.md
  - AGENTS.md → "design records" on GitHub
- **New features went in without revisiting older promises:**
  - Credentials broke the eject, shell-env and passphrase claims.
  - Launch records changed what status shows.
  - The package rework left the LEGACY wording behind.
- **Generated pages aren't independent.**
  - `commands.md` comes from the cobra Shorts.
  - The in-box config reference comes from the site page.
  - The README tldrs are pinned to the cookbook headings.
  - Edit the source, then regenerate in the same commit.
- **Voice.**
  - Aphorisms, first-person asides, "honest" used 9 times, contrast-ad lines, and a mix of `—` and `--`.
  - Dated process notes in shipped text: "2026-07-07, three boxes", "since 2026-08", "(today)".

## Found along the way: product, not docs (your call; none acted on)

- **Forgotten passphrase.** There's no way to replace a credential file's key after you forget it, short of hand-editing the `[credentials]` block.
- **Piped first credential.** The first `byre credentials set` on a file can't take piped input, because creating the key needs a terminal. The docs explain a "save a temporary value first" workaround instead.
- **Eject.** `byre dockerfile` has no way to write out its build context, so the eject doesn't work.
- **`skill list` descriptions** carry ADR numbers and dates, and the templates have no description at all.
- **Release housekeeping.** The Homebrew cask homepage URL needs fixing, and there may be a missing v1.11.0 tag.

## Where reviewers disagreed

- **EJECTING.md.** Grok and Mimo rated it fine; both Opus passes and Codex said the build fails. **Checked: it fails.** The COPY lines need files that `byre dockerfile` never writes.
- **DELIVER.md "Cmd-Shift-Ctrl-4".** Mimo called it a typo. **It's correct:** that's the macOS shortcut for capturing a region to the clipboard.
- **Quickstart.** Mimo and Grok called it a light edit because the happy path is accurate. Opus and Codex said rewrite because it stops before login. Under the DX lens it's a rewrite.
- **Security model.** Grok ranked it #1; it sits in phase 6 here because the DX lead puts it behind the front door. Its errors are already in "Wrong today", so they get fixed early anyway.
- **Reviewer quality.**
  - Mimo was the most lenient and the least verified, and found nothing the others missed.
  - Codex caught the most bugs nobody else did:
    - the passphrase remedy
    - firstrun hooks
    - the `byre shell` env
    - `run_args` labels
    - the agent key's missing values
    - pack metadata
    - firewall-open matching by IP
