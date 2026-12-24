// form.go owns the editor core: the model, field/mode enums, Run, the Update
// dispatch, and the main form screen (modeForm); the other modes live in their
// own files (listitem.go, volumes.go, skills.go, textblock.go, complete.go).
package configui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/gen"
	"github.com/pjlsergeant/byre/internal/hostexec"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/onboard"
	"github.com/pjlsergeant/byre/internal/packages"
	"github.com/pjlsergeant/byre/internal/skills"
)

// Result is what Run hands its caller when the editor closes.
type Result struct {
	// Saved reports whether the caller should report the config as written:
	// a ctrl+s save landed, or the file ends NET-different from its open-time
	// bytes (false = the file ends as it began -- untouched, or edited and
	// restored -- see reportSaved).
	Saved bool
	// Kept names the files from $EDITOR that byre left on disk: ones it did
	// not apply (a ctrl+e copy that was refused or could not be published,
	// an $EDITOR value the field could not hold) and ones it could not
	// remove. The caller prints one line per path so nothing on disk goes
	// unnamed.
	Kept []string
}

// Run shows the interactive editor for cfg. templates and agents populate
// the pickers. Saving happens inside the UI (explicit ctrl+s, or a ctrl+e
// copy byre publishes), so the user can edit, save, and keep editing;
// quitting never writes. prepare (nil = no-op) runs before every write -- an
// explicit save or a ctrl+e apply -- so the caller can defer creating the
// target's directory until the user actually commits: opening the editor and
// quitting must leave no trace.
// guard, when non-nil, wraps every write in the caller's lock -- the lock
// that belongs to the file being edited (a project store's setup lock, a
// layer's lock, the global config's default lock).
// liveNote (empty = none) qualifies the exposure headline when the caller
// found a box already running for this project: the headline's NEXT-LAUNCH
// semantics are unchanged, and the note labels them.
// creds (nil = none) is the credential write path for this file: the Env
// screen's credential kinds appear only where one exists, and every value
// typed there rides it -- the editor encrypts nothing itself.
// Result.Kept is filled on every return, the error return included.
func Run(title, filePath string, cfg config.Config, templates, agents, skillOpts []string, skillDescs map[string]string, inh Inherited, vols VolumeAdmin, creds CredentialAdmin, target Target, prepare func() error, guard func(func() error) error, roots hostexec.Roots, liveNote string) (Result, error) {
	m := newModel(title, filePath, cfg, templates, agents, skillOpts, skillDescs, inh, vols, target)
	m.creds = creds
	m.prepare = prepare
	m.guard = guard
	m.editorRoots = roots
	m.liveNote = liveNote
	fm, err := runProgram(m)
	final, ok := fm.(model)
	if err != nil {
		if ok {
			return Result{Kept: stillOnDisk(final.kept)}, err
		}
		return Result{}, err
	}
	return Result{Saved: final.reportSaved(), Kept: stillOnDisk(final.kept)}, nil
}

// stillOnDisk drops the kept paths that provably no longer exist, so the
// caller never names a file that is gone, whichever path removed it. A path
// whose existence cannot be told stays listed.
func stillOnDisk(paths []string) []string {
	var out []string
	for _, p := range paths {
		if there, err := hostopen.ExistsNoFollow(p); there || err != nil {
			out = append(out, p)
		}
	}
	return out
}

// runProgram runs the Bubble Tea program; a variable so a test can drive the
// model without a terminal and see what Run hands back.
var runProgram = func(m tea.Model) (tea.Model, error) { return tea.NewProgram(m).Run() }

// fieldID identifies one editable row, in focus order.
type fieldID int

const (
	fBase fieldID = iota
	fTemplate
	fAgent
	fEngine
	fApt
	fFiles      // [files]: a project file staged so a raw Dockerfile line can read it
	fSkillFiles // read-only view of the payload files skills bake into the image
	fEnv
	fEgress
	fMounts
	fVolumes // [[volumes]] declarations: named storage that survives rebuilds
	fRunArgs
	fDockerfilePre
	fDockerfilePost
	fPorts
	fSkills
	fMCP             // [[mcp]] declarations (wiring, not grants — ADR 0033)
	fClaudeSkills    // [[claude_skills]] declarations (wiring, the MCP genus)
	fContext         // [[context]] standing instructions (ADR 0043)
	fWorktreeSibling // checkbox: worktrees beside the repo
	fWorktreeBase    // text: base dir for worktrees (when not sibling)
	fExtends         // parent named layer (the extends chain pointer)
	fSkipQuestions   // checkbox: configure new projects from stored answers, unasked
	fSeedPrefs       // tri-state: seed_prefs (on / off / inherit), ADR 0045
	fSources         // read-only view of [sources] acquisition hints
	fSharedAuth      // read-only view of [defaults].shared_auth (the picker writes it)
	// fVolumeData is the ENGINE side of volumes: what is on disk right now and
	// the ad-hoc clear. Separate from fVolumes because they answer different
	// questions with different blast radii -- one edits a declaration in this
	// file, the other deletes data on the machine -- and only this one needs an
	// engine, so the global and layer editors carry the declarations without it.
	fVolumeData

	// fCount bounds the enum and must stay last. The fieldInfos growth guard
	// (fields_test.go) walks fBase..fCount-1 and counts against fCount, so a
	// field declared BELOW this line is never checked for its metadata row and
	// renders a blank label from the map's zero value.
	fCount
)

// Target says which kind of file this editor session edits: a project's
// byre.config, the global default.config, or a named layer's layer.config.
// The layer target is the project form minus the template picker (shape
// selection has one owner, the project config) and minus project volumes.
// followForTarget maps an editor target to its symlink trust class (see
// Save): only the project-store config is reachable from inside a box.
func followForTarget(t Target) bool { return t != TargetProject }

type Target int

const (
	TargetProject Target = iota
	TargetGlobal
	TargetLayer
)

// section groups fields under a header in the form (grants foregrounded).
type section struct {
	title  string
	fields []fieldID
}

// labelWidth is the padded width of the label column ("Dockerfile before" is longest).
const labelWidth = 17

// accentColor is the ONE structural color: the cursor, section headers, and
// the focused picker selection. ANSI 4-bit, so the terminal theme picks the
// shade and monochrome terminals drop it cleanly. A single-colour run
// carries fixed semantics: red = errors, green = saved, and yellow is
// warnStyle's alone (cross-project reach must never blend in). Rainbow
// cycles every hue per character, so it is its own signal, reserved for
// warnings whose failure is silent (rainbow).
var accentColor = lipgloss.Color("6")

var (
	focusStyle  = lipgloss.NewStyle().Bold(true)
	accentStyle = lipgloss.NewStyle().Foreground(accentColor)
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	selStyle    = lipgloss.NewStyle().Reverse(true)                                    // chosen option, unfocused row
	selFocus    = lipgloss.NewStyle().Reverse(true).Bold(true).Foreground(accentColor) // chosen option, focused row
	dimStyle    = lipgloss.NewStyle().Faint(true)
	// errStyle is for BANNERS — the unsaved dot, destructive confirms, the
	// comment warning. Actual error messages get errTextStyle (bold red, via
	// errLine); on a monochrome terminal both degrade to the same bold.
	errStyle     = lipgloss.NewStyle().Bold(true)
	errTextStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
	okStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	// warnStyle marks cross-project reach — the one thing in this UI that
	// escapes the current scope must not blend in (ANSI yellow, bold).
	warnStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("3"))
)

// rainbowStyles cycle bold red, orange, yellow, green, blue, purple.
var rainbowStyles = func() []lipgloss.Style {
	var styles []lipgloss.Style
	for _, hue := range []string{"196", "208", "226", "46", "33", "129"} {
		styles = append(styles, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(hue)))
	}
	return styles
}()

// rainbow paints each non-space rune the next hue. It is reserved for
// warnings whose failure is silent until later -- a key that saves fine and
// that ssh rejects at use time -- so they cannot read as one more note.
// Spaces pass through unpainted. Through lipgloss the colour profile
// applies: on a monochrome terminal (and under go test) the text comes out
// plain and contiguous.
func rainbow(s string) string {
	var b strings.Builder
	i := 0
	for _, r := range s {
		if r == ' ' {
			b.WriteRune(r)
			continue
		}
		b.WriteString(rainbowStyles[i%len(rainbowStyles)].Render(string(r)))
		i++
	}
	return b.String()
}

// uiMode is the current screen: the field form, a list field's item browser, or
// a single-item add/edit editor.
type uiMode int

const (
	modeForm uiMode = iota
	modeList
	modeItem
	modeMenu // per-row action menu over a list row (ADR 0018)
	modeVolumes
	modeText
	modeSkills
	modeCredPass   // the per-file passphrase modal, before a file's first credential
	modeCredRekey  // the passphrase-rotation modal, over a file that already has an identity
	modeCredText   // explicit, visible, in-memory credential draft editor
	modeCredUnlock // the unlock page: the SSH unlock key, and the way to the rekey modal
)

type kvItem struct{ Key, Value string }

type model struct {
	title, filePath string
	base            config.Config // original, so untouched fields round-trip

	// The discovered lists, kept so state can be rebuilt after an external
	// ($EDITOR) edit reloads the file.
	templates, agents, skillOpts []string
	// skillDescs maps a skill name to its one-line description (skill.toml
	// `description`), shown dimmed beside the name in the skills screen so
	// near-namesakes (claude vs claude-shared-auth) are tellable apart at the
	// point of choice. Missing entries render as just the name.
	skillDescs map[string]string
	// inh is the read-only provenance input (ADR 0018): the resolved lower
	// cascade per template plus skill runtime contributions, so every screen
	// can show effective state instead of lying with this layer's raw entries
	// (the editor edits one layer; effect is cascade-wide).
	inh Inherited

	vols VolumeAdmin // nil = no Volumes section
	// creds is the credential write path for THIS file (nil = none, and the
	// Source picker then omits the credential kinds).
	creds    CredentialAdmin
	sections []section // rendered groups (Grants / Build / Advanced)
	order    []fieldID // flattened focus order across all sections

	ti        textinput.Model // base image editor
	wtBase    textinput.Model // worktree base-path editor (fWorktreeBase)
	wtSibling bool            // fWorktreeSibling checkbox: worktrees beside the repo
	// skipQuestions is [defaults].skip_questions: onboarding configures a new
	// project from the stored answers instead of asking.
	skipQuestions bool
	// seedPrefsSel is seed_prefs as a picker index into seedPrefsOpts. The key
	// is a THREE-state pointer (ADR 0045) -- unset inherits, an explicit false
	// turns an inherited opt-in back off -- so a checkbox could not express it:
	// it would have written `seed_prefs = false` for "I didn't say", which is a
	// different instruction to the cascade.
	seedPrefsSel int
	target       Target // which kind of file this session edits
	followFile   bool   // followForTarget(target), fixed at open

	tmplOpts, agentOpts, engineOpts []string
	tmplSel, agentSel, engineSel    int
	// The value each picker's inherit row stands for ("" = no inherit row).
	// Kept beside the options rather than parsed back out of the row label:
	// selecting inherit means the EFFECTIVE value is the inherited one, and
	// every reader of "what is selected" needs that, not the row text.
	tmplInherit, agentInherit, engineInherit string
	// Whether the sentinel is a DELIBERATE answer: the FILE said it
	// literally (`agent = "none"`, `engine = "auto"`), or the user's LAST
	// move on the picker landed on it. Onboarding writes both axes
	// explicitly so an explicit no beats a layer added later; a save must
	// give that back, and a no chosen in the editor earns the same standing
	// -- with nothing below at the moment of choice the sentinel row is also
	// how absence displays, so without this bit the choice is
	// indistinguishable from never having been made, and a later extends
	// flip would show it as inheriting the layer's agent. It follows the
	// user's last move, never accumulates: a stored none the user moves off
	// to inherit is withdrawn, or dropping the layer afterwards would write
	// the none back and undo the choice. Part of sig(), because it changes
	// what a save writes.
	tmplStored, agentStored, engineStored bool
	extOpts                               []string // EXTENDS picker (named layers + none)
	extSel                                int

	// Structured working state for the list fields.
	apt          []string
	env          []kvItem
	files        []kvItem // [files]: project-relative source -> absolute in-image destination
	hostEnv      []kvItem // [env_from_host]: key -> scheme source ("" = disabled here)
	mounts       []config.Mount
	volumes      []config.Volume // [[volumes]] declarations incl. `!name` removal markers
	ports        []config.Port
	egress       []string             // firewall-allowlist extensions, host[:port] (ADR 0019)
	mcps         []config.MCP         // [[mcp]] declarations incl. `!name` closure markers
	claudeSkills []config.ClaudeSkill // [[claude_skills]] declarations incl. `!name` closure markers
	contexts     []config.ContextDecl // [[context]] declarations incl. `!name` closure markers

	// itemProse is the [[context]] item editor's inline-text draft, edited
	// via the $EDITOR handoff; prosePath is the temp file while $EDITOR has
	// it (non-empty routes editorClosedMsg back to the item editor).
	itemProse string
	prosePath string
	// envEditPath is the temp file while $EDITOR has an [env] value
	// (envedit.go); non-empty routes editorClosedMsg back to the item editor.
	envEditPath string
	// itemVolume is the declaration an OVERRIDE of an inherited volume starts
	// from. Overriding opens the ADD editor (editIndex -1), so without this
	// there is no entry to carry the scope and seed the form does not author --
	// and shadowing a machine-scoped volume would silently rescope it to this
	// project. nil for a plain add.
	itemVolume *config.Volume
	// itemMount is the same ride-along for mounts: the inherited declaration
	// being shadowed. The mode picker collapses disabled+ro/rw into one
	// "disabled" option in vals, so without the base entry the commit path
	// cannot restore the underlying ro/rw and would write Mode "ro" for every
	// override that lands disabled. nil for a plain add.
	itemMount *config.Mount
	skills    []string // enabled skill names (multi-select)

	// Freeform raw-tier working state (edited as text blocks).
	runArgs string // one arg per line
	dfPre   string // dockerfile_pre lines
	dfPost  string // dockerfile_post lines

	savedSig string
	uiWrote  bool // a ctrl+s save landed — reportSaved is unconditionally true then

	// openRaw/openErr snapshot filePath as the editor OPENED (Err non-nil =
	// absent); reportSaved compares the quit-time file against it so an
	// $EDITOR round-trip that nets out byte-identical reports "unchanged".
	openRaw []byte
	openErr error

	// prepare runs before anything can write filePath (ctrl+s save, a ctrl+e apply);
	// nil = no-op. The project editor passes Bootstrap here so an uninitialized
	// project is enrolled in ~/.byre/projects only when a write actually lands
	// (and re-runs it per write — see runPrepare).
	prepare func() error

	// fileEdit is the whole-file ctrl+e copy (fileedit.go): non-nil while
	// $EDITOR has it (fileEditOpen, which routes editorClosedMsg) and while
	// it is the pending edit a later ctrl+e reopens.
	fileEdit     *fileCopy
	fileEditOpen bool
	// kept lists the temp files byre left on disk because their content was
	// not applied; Run hands it to the caller, which names each path.
	kept []string

	mode  uiMode
	focus int // form row (modeForm)

	// modeList
	listField fieldID
	listCur   int // 0..len(rows); the last index is the "+ add" row

	// modeMenu (per-row actions over the list row under the cursor)
	menuRow listRow
	menuCur int

	// modeVolumes
	volList      []VolumeStatus
	volNotes     []string // engine degrade notes (unreachable engine → copies not shown)
	volCur       int
	volPendClear int  // index awaiting a delete/clear confirm, or -1
	volPendEmpty bool // the pending confirm is a clear (empty in place), not a delete
	volErr       string
	volNote      string // what the last delete/clear did
	volReturn    uiMode // where esc goes: the form, or the declaration list it was opened from

	// modeSkills (multi-select)
	skillCur int

	// modeText (freeform text-block editor)
	ta        textarea.Model
	textField fieldID
	// textErr is the overlay's own error line (a failed $EDITOR round-trip):
	// the overlay doesn't render errMsg.
	textErr string
	// textRaw is the overlay's text exactly as it came in (from the config or
	// back from $EDITOR) and textShown is what the textarea made of it: the
	// widget rewrites tabs as spaces and drops control characters, so until
	// a keystroke changes the buffer (textEdited), the text the overlay
	// hands on is textRaw.
	textRaw, textShown string
	textEdited         bool

	// modeItem
	inputs      []textinput.Model
	inputLabels []string
	itemFocus   int  // control index; inputMap below says what it means
	itemHasMode bool // the editor carries a segmented picker
	// itemHostEnv routes the Env screen's item editor to the env_from_host
	// widget: both kinds of row live on that screen, so listField alone
	// cannot say which one is open.
	itemHostEnv   bool
	itemMode      int      // selected picker option
	itemModeOpts  []string // picker options (mounts: ro/rw/disabled; mcp: local/remote)
	itemModeLabel string   // picker row label ("Mode", "Kind")
	itemModeFirst bool     // picker renders/focuses BEFORE the inputs (mcp: Kind drives the form)
	// The second segmented picker, always last: a form whose entry carries
	// two independent closed vocabularies (volumes: role, and sharing) needs
	// two controls, and folding them into one picker would offer combinations
	// the grammar does not have.
	itemHasMode2   bool
	itemMode2      int
	itemMode2Opts  []string
	itemMode2Label string
	editIndex      int // -1 = adding a new item
	itemErr        string

	// modeCredPass (the passphrase that wraps this file's credential identity)
	credPassInputs [2]textinput.Model
	credPassFocus  int
	credPassErr    string
	// credPending is the accepted value waiting on that passphrase; nil
	// whenever the modal is not the reason the editor is here.
	credPending *pendingCredential
	credDraft   string // hidden draft accepted by the multiline editor
	// credDraftMarks are the accepted draft's converted line breaks
	// (credentialText.marks), so a reopened editor reads the same bytes the
	// same way and ^t still restores what was pasted. In memory only, never
	// written or shown, and cleared or replaced with credDraft.
	credDraftMarks []uint8
	// credDraftCycled is credentialText.cycled for the accepted draft, with
	// the same lifetime as credDraftMarks.
	credDraftCycled    bool
	credMultiline      bool
	credText           credentialText
	credTextVisible    bool // visibility warning acknowledged
	credTextTransition credentialTextTransition
	credTextKeys       []tea.KeyMsg // retain fast typing while entering the visible editor
	credInputWarning   string       // persistent until the editor is explicitly opened
	// modeCredRekey (rotate the passphrase on a file that already has an identity)
	credRekeyInputs [3]textinput.Model
	credRekeyFocus  int
	credRekeyErr    string
	// credRekeyCurrent is the current passphrase the SSH agent supplied for
	// a key-locked file (unreadable here), nil when it is to be typed;
	// credRekeyNotes say why the agent gave none.
	credRekeyCurrent CheckedUnlockKey
	credRekeyNotes   []string
	// credHasIdentity/credProbeErr are probeCredentialIdentity's answer for
	// the Env screen: whether this file's [credentials] block exists, or why
	// byre could not tell. The item-editor notes and the list's rekey
	// surface both read it.
	credHasIdentity bool
	credProbeErr    string
	// credUnlock is the same probe's read of how the file unlocks: the
	// Env list's standing row and the unlock page show it.
	credUnlock UnlockState

	// The first-credential modal's other choice: an SSH unlock key instead
	// of a typed passphrase. credPassOnChoice is focus on the choice row
	// itself; credPassAbove is the key a file above this one offers.
	credPassUseKey   bool
	credPassOnChoice bool
	credPassKeyInput textinput.Model
	credPassAbove    *offeredUnlockKey
	// credPassDone is the line the modal shows after a write that locked
	// the file to a key, until a key dismisses it.
	credPassDone string

	// modeCredUnlock (the unlock page behind the Env list's standing row)
	unlock unlockPage
	// agent is the SSH agent request in flight, nil when none is: the one
	// thing a page waits on. Its result arrives as a message carrying its
	// generation, and any other generation is a late answer to discard.
	agent    *agentWait
	agentGen int

	width       int
	height      int
	errMsg      string
	status      string
	confirmQuit bool
	// confirmOverwrite is armed when a save hit ErrDrift: the file moved
	// under this session. y overwrites wholesale (the user's buffer becomes
	// the file), anything else cancels. Rare enough not to deserve a merge.
	confirmOverwrite bool
	forceSave        bool
	// saveBase is the drift baseline: the file as this session last KNEW it
	// (at open, or after its own write: a save or a published ctrl+e copy). Distinct from
	// openRaw, which stays pinned at open time to answer reportSaved's
	// net-change question.
	saveBase    []byte
	saveBaseErr error
	// guard wraps each write in the caller's lock (nil = write directly).
	guard func(func() error) error
	// editorRoots are the directories this project's box can write, used for
	// the one binary the ^e handoff resolves: the shell byre execs the user's
	// $EDITOR through. Zero value (a global or layer edit, which belongs to no
	// project) means nothing to decline.
	editorRoots hostexec.Roots
	// liveNote qualifies the exposure headline when a box is already running
	// for this project (the caller probes; this package never touches an
	// engine). Empty = no note, which is also every global/layer edit.
	liveNote string
}

func newModel(title, filePath string, cfg config.Config, templates, agents, skillOpts []string, skillDescs map[string]string, inh Inherited, vols VolumeAdmin, target Target) model {
	// Snapshot the on-disk bytes as OPENED, so reportSaved (Run's saved
	// return) can judge an $EDITOR-only session by NET content against them.
	openRaw, openErr := hostopen.ReadFileBounded(filePath, followForTarget(target), config.MaxConfigBytes)
	// The model's STATE and its drift baseline must come from ONE read. The
	// caller parsed the file too (it fails early on a broken one), but between
	// its parse and this read another session can land a write: the form would
	// then hold the old config while the baseline recorded the new bytes, and
	// a save would see no drift and revert that session silently -- the exact
	// hole drift detection exists to close. Re-parsing the bytes just read
	// closes it; a byte slice that no longer parses (or a failed read) falls
	// back to the caller's already-validated config.
	if openErr == nil {
		if reparsed, perr := config.Parse(openRaw); perr == nil {
			cfg = reparsed
		}
	}
	ti := textinput.New()
	ti.Prompt = ""
	ti.Focus()
	wtBase := textinput.New()
	wtBase.Prompt = ""
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.SetWidth(76)
	ta.SetHeight(10)

	// Grants lead (security-weighty: what the box can reach), then Build, then the
	// Advanced escape hatches. Volumes sits in Advanced, and only when engine-backed.
	// [files] sits with the raw Dockerfile blocks, not in BUILD, because it is
	// only useful in relation to them: the build context holds nothing of the
	// project except what files stages, so `RUN pip install -r ...` has
	// nothing to read until this puts it there (gen COPYs project files in
	// the project block, after dockerfile_pre and before dockerfile_post --
	// so it is a POST line that can read one; the COPY-before-raw property
	// belongs to skill files). Listed before them, in the order the user
	// thinks: stage the file, then run against it.
	//
	// Not in BUILD on purpose. Overriding a skill's payload from a project
	// config is not a workflow byre encourages -- fork the skill -- so the
	// editable half is an advanced build-input mechanism, and the skill rows
	// on that screen are there to be READ (and to warn about a destination
	// collision), not acted on.
	// Volume DECLARATIONS ride every target: they are ordinary cascade
	// grammar, so a layer or the global default may declare them, and the
	// engine has no say in what a file says. Only the DATA row needs a
	// VolumeAdmin -- without an engine there is nothing to list or clear.
	advanced := []fieldID{fRunArgs, fFiles, fDockerfilePre, fDockerfilePost, fVolumes}
	if vols != nil {
		advanced = append(advanced, fVolumeData)
	}
	// MCP servers sit in BUILD, not GRANTS: declarations are wiring, like
	// packages (ADR 0033) — their CARRIED egress/env show in the grant rows.
	sections := []section{
		{"GRANTS — what this box can reach", []fieldID{fMounts, fPorts, fEgress, fEnv}},
		{"BUILD — how the box is made", []fieldID{fBase, fTemplate, fAgent, fEngine, fSeedPrefs, fApt, fSkills, fSkillFiles, fSources, fMCP, fClaudeSkills, fContext}},
	}
	switch target {
	case TargetGlobal:
		// In default.config, template/agent are the first-run picker's
		// PRE-SELECTIONS — the resolver strips them from every resolved config,
		// so filing them under BUILD would claim they shape boxes. Their own
		// section says what they actually do (the global editor
		// presented inert favourites as live machine-wide config).
		sections = []section{
			{"GRANTS — what every box can reach (defaults for all projects)", []fieldID{fMounts, fPorts, fEgress, fEnv}},
			{"ONBOARDING FAVOURITES — pre-selected in the first-run picker; applies nothing to any box", []fieldID{fTemplate, fAgent}},
			{"BUILD — defaults for how boxes are made", []fieldID{fBase, fEngine, fSeedPrefs, fApt, fSkills, fSkillFiles, fSources, fMCP, fClaudeSkills, fContext}},
			// worktree_base is a global/host preference; only the --global editor
			// shows it (in a project editor it would falsely read "unset — will
			// refuse" whenever a global default is actually inherited).
			{"WORKTREES — where `byre worktree` creates them", []fieldID{fWorktreeSibling, fWorktreeBase}},
			// [defaults]: picker state. Template and Agent are NOT here on
			// purpose -- they are plain top-level keys, kept where they have
			// always lived -- but they are favourites all the same: resolution
			// strips both from every project (config.StripFavourites), so the
			// label must not promise they shape boxes. It once said "real
			// config, not just prefill", the opposite of the FAVOURITES header
			// two sections up.
			{"DEFAULTS — picker state; Template and Agent above are favourites too, kept as plain keys", []fieldID{fSkipQuestions, fSharedAuth}},
		}
	case TargetLayer:
		// A layer carries the full vocabulary EXCEPT template (shape selection
		// has one owner, the project config) — same form, no template picker.
		sections = []section{
			{"GRANTS — what boxes built on this layer can reach", []fieldID{fMounts, fPorts, fEgress, fEnv}},
			{"BUILD — what this layer adds to boxes", []fieldID{fBase, fAgent, fEngine, fSeedPrefs, fApt, fSkills, fSkillFiles, fSources, fMCP, fClaudeSkills, fContext}},
		}
	}
	// The chain pointer: project configs and layers may name a parent layer;
	// default.config has no chain slot (the resolver refuses one).
	if target != TargetGlobal {
		sections = append(sections, section{"EXTENDS — a named layer this config builds on", []fieldID{fExtends}})
	}
	sections = append(sections, section{"ADVANCED", advanced})
	var order []fieldID
	for _, s := range sections {
		order = append(order, s.fields...)
	}

	m := model{
		title:        title,
		filePath:     filePath,
		templates:    templates,
		agents:       agents,
		skillOpts:    skillOpts,
		skillDescs:   skillDescs,
		inh:          inh,
		vols:         vols,
		sections:     sections,
		order:        order,
		ti:           ti,
		wtBase:       wtBase,
		target:       target,
		followFile:   followForTarget(target),
		ta:           ta,
		width:        80,
		volPendClear: -1,
		openRaw:      openRaw,
		openErr:      openErr,
		saveBase:     openRaw, // drift baseline starts at open, then tracks
		saveBaseErr:  openErr,
	}
	return m.loadConfig(cfg)
}

// loadConfig (re)initializes the editable working state from cfg, preserving the
// discovered template/agent lists. Used both at open and after an external
// ($EDITOR) edit reloads the file from disk.
//
// A configured value that isn't in the discovered/known set (a not-installed
// template/agent, an unusual engine) is preserved as an option, so opening the
// editor and saving unrelated edits never silently rewrites it; a truly invalid
// value surfaces via Save's validation rather than being coerced.
func (m model) loadConfig(cfg config.Config) model {
	m.base = cfg
	m.ti.SetValue(cfg.Base)
	// Whether the FILE said each sentinel literally; the pickers below read
	// these on every save, and a mid-session rebuild must not lose them.
	m.tmplStored = cfg.Template == noneOption
	m.agentStored = cfg.Agent == noneOption
	m.engineStored = cfg.Engine == "auto"
	// The EXTENDS picker first: loadable layers plus, like every picker, the
	// stored value even when it isn't offerable (a dangling extends must
	// survive an unrelated open-and-save, and fail loudly at develop instead).
	// It is set before the scalar pickers because their inherit rows fold the
	// chain it names -- a layer's agent is genuinely below this file.
	m.extOpts = pickerOpts(m.inh.LayerNames, cfg.Extends)
	m.extSel = indexOf(m.extOpts, config.OrNone(cfg.Extends))
	m = m.scalarPickers(cfg.Template, cfg.Agent, cfg.Engine)
	m.apt = append([]string{}, cfg.Apt...)
	m.env = envItems(cfg.Env)
	m.files = envItems(cfg.Files)
	m.hostEnv = envItems(cfg.EnvFromHost)
	m.mounts = append([]config.Mount{}, cfg.Mounts...)
	m.volumes = append([]config.Volume{}, cfg.Volumes...)
	m.ports = append([]config.Port{}, cfg.Ports...)
	m.egress = append([]string{}, cfg.Egress...)
	m.mcps = append([]config.MCP{}, cfg.MCPs...)
	m.claudeSkills = append([]config.ClaudeSkill{}, cfg.ClaudeSkills...)
	m.contexts = append([]config.ContextDecl{}, cfg.Contexts...)
	m.skills = append([]string{}, cfg.Skills...)
	m.runArgs = strings.Join(cfg.RunArgs, "\n")
	m.dfPre = strings.Join(cfg.DockerfilePre, "\n")
	m.dfPost = strings.Join(cfg.DockerfilePost, "\n")
	m.skipQuestions = cfg.Defaults.SkipQuestions
	m.seedPrefsSel = seedPrefsSel(cfg.SeedPrefs)
	// worktree_base is a 3-state choice: "sibling" (checkbox on), a path (checkbox
	// off, path set), or unset (checkbox off, path empty -> byre worktree refuses).
	switch v := strings.TrimSpace(cfg.WorktreeBase); v {
	case "sibling":
		m.wtSibling = true
		m.wtBase.SetValue("")
	case "":
		m.wtSibling = false
		m.wtBase.SetValue("")
	default:
		m.wtSibling = false
		m.wtBase.SetValue(v)
	}
	m.savedSig = m.sig()
	return m
}

// scalarPickers (re)builds the template, agent and engine pickers -- options,
// inherit rows and selections -- from the lower cascade under the CURRENT
// extends and template selections. tmpl, agent and engine are this file's own
// instructions as WRITTEN: "" (absent: inherit), the sentinel (the off-switch),
// or a concrete value. loadConfig passes the file's values; reinherit passes
// what each picker would write right now, so a mid-session flip of the
// template or extends picker changes what the rows MEAN (the inherit row
// names the new lower value; absence lands on it) and never what the file
// says. Selections are rebuilt from those written values, not carried by
// index: the option list itself changes shape when an inherit row appears or
// goes.
//
// Template first, and its selection with it: the agent/engine inherit rows
// consult the selected template as part of the lower cascade.
func (m model) scalarPickers(tmpl, agent, engine string) model {
	tmplLower := m.lowerScalar(func(c config.Config) string { return c.Template }, false)
	m.tmplInherit = tmplLower
	m.tmplOpts = scalarOpts(m.templates, tmpl, tmplLower, noneOption, false)
	m.tmplOpts = appendPickerProblems(m.tmplOpts, m.inh.Catalog, packages.KindTemplate, false)
	m.tmplSel = scalarSel(m.tmplOpts, tmpl, noneOption)

	agentLower := m.lowerScalar(func(c config.Config) string { return c.Agent }, true)
	m.agentInherit = agentLower
	m.agentOpts = scalarOpts(m.agents, agent, agentLower, noneOption, false)
	// Problem rows appear in pickers disabled-with-reason.
	m.agentOpts = appendPickerProblems(m.agentOpts, m.inh.Catalog, packages.KindSkill, true)
	// The selection stays on the stored value EVEN when it is a disabled
	// problem row: the form writes whatever is selected on save, so moving the
	// selection here would silently swap the user's template/agent just by
	// opening the editor. Cycling away skips disabled rows (and can't come
	// back) -- changing off a broken value is deliberate, keeping it isn't a
	// choice the editor makes for you.
	m.agentSel = scalarSel(m.agentOpts, agent, noneOption)

	engineLower := m.lowerScalar(func(c config.Config) string { return c.Engine }, true)
	m.engineInherit = engineLower
	m.engineOpts = scalarOpts([]string{"docker", "podman"}, engine, engineLower, "auto", true)
	m.engineSel = scalarSel(m.engineOpts, engine, "auto")
	return m
}

// reinherit rebuilds the scalar pickers after the template or extends
// selection moved. Their inherit rows describe the cascade BELOW this file,
// and that cascade just changed under them: baked once at open, the agent
// picker kept offering "none" with no inherit row after a template that sets
// an agent was picked, so "none" wrote absent (nothing to be told apart
// from) and the next develop handed the box the template's agent despite the
// explicit no -- the editor misreporting effective state, which P0 ranks
// with an engine defect. Each picker is re-seeded from what it would WRITE,
// so the file's instruction survives the flip and only its meaning updates.
func (m model) reinherit() model {
	return m.scalarPickers(
		fromScalar(m.tmplOpts, m.tmplSel, noneOption, m.tmplStored),
		fromScalar(m.agentOpts, m.agentSel, noneOption, m.agentStored),
		fromScalar(m.engineOpts, m.engineSel, "auto", m.engineStored),
	)
}

// seedPrefsOpts are the tri-state's rows, in picker order. Inherit comes last,
// consistently with the other exceptional meta-choices.
var seedPrefsOpts = []string{"on", "off", "inherit"}

const seedPrefsInherit = 2

// seedPrefsSel maps the stored pointer onto a picker row, and seedPrefsValue
// maps a row back. The pair is the whole tri-state contract: indices 0 and 1
// write explicit true/false; index 2 removes the key.
func seedPrefsSel(v *bool) int {
	switch {
	case v == nil:
		return seedPrefsInherit
	case *v:
		return 0
	default:
		return 1
	}
}

func seedPrefsValue(sel int) *bool {
	yes, no := true, false
	switch sel {
	case 0:
		return &yes
	case 1:
		return &no
	default:
		return nil
	}
}

// envItems converts the config env map into a stable, sorted-by-key slice for
// ordered editing.
func envItems(m map[string]string) []kvItem {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]kvItem, 0, len(keys))
	for _, k := range keys {
		out = append(out, kvItem{Key: k, Value: m[k]})
	}
	return out
}

func (m model) Init() tea.Cmd { return textinput.Blink }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case credentialRevealMsg, credentialHiddenMsg, credentialClosedMsg:
		return m.credentialTextTransitionMsg(msg)
	case agentDoneMsg:
		return m.onAgentDone(msg), nil
	case agentProbeMsg:
		return m.onAgentProbe(msg), nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Full clear on resize: the inline renderer repaints only the lines
		// it knows it drew, but a SHRINK makes previously-drawn (old-width)
		// lines wrap in the terminal, occupying more physical rows than the
		// renderer's count — the overflow lingers as stale fragments above
		// the frame (live field report, 2026-07-17: duplicated rows after
		// resizing a few times).
		return m, tea.ClearScreen
	case editorClosedMsg:
		if m.prosePath != "" {
			if m.mode == modeText {
				return m.onTextEditorClosed(msg.err), nil
			}
			return m.onProseEditorClosed(msg.err), nil
		}
		if m.envEditPath != "" {
			return m.onEnvEditorClosed(msg.err), nil
		}
		if m.fileEditOpen {
			return m.onFileEditorClosed(msg.err), nil
		}
		return m, nil
	case tea.KeyMsg:
		switch m.mode {
		case modeList:
			return m.updateList(msg)
		case modeItem:
			return m.updateItem(msg)
		case modeMenu:
			return m.updateMenu(msg)
		case modeVolumes:
			return m.updateVolumes(msg)
		case modeText:
			return m.updateText(msg)
		case modeSkills:
			return m.updateSkills(msg)
		case modeCredPass:
			return m.updateCredPass(msg)
		case modeCredRekey:
			return m.updateCredRekey(msg)
		case modeCredText:
			return m.updateCredText(msg)
		case modeCredUnlock:
			return m.updateCredUnlock(msg)
		default:
			return m.updateForm(msg)
		}
	}
	// Non-key messages (cursor blink) go to whichever editor is live.
	var cmd tea.Cmd
	switch {
	case m.mode == modeText:
		m.ta, cmd = m.ta.Update(msg)
	case m.mode == modeItem && m.credentialItem():
		// Only blink the cursor. A late clipboard result from another input
		// must not bypass the credential form's key-level refusal.
		if fi := m.itemInputIndex(); fi >= 0 {
			m.inputs[fi].Cursor, cmd = m.inputs[fi].Cursor.Update(msg)
		}
	case m.mode == modeItem && len(m.inputs) > 0 && m.itemFocus < len(m.inputs):
		m.inputs[m.itemFocus], cmd = m.inputs[m.itemFocus].Update(msg)
	case m.mode == modeCredPass:
		if in := m.credPassFocused(); in != nil {
			*in, cmd = in.Update(msg)
		}
	case m.mode == modeCredUnlock:
		if in := m.unlockFocused(); in != nil {
			*in, cmd = in.Update(msg)
		}
	case m.mode == modeCredRekey:
		m.credRekeyInputs[m.credRekeyFocus], cmd = m.credRekeyInputs[m.credRekeyFocus].Update(msg)
	case m.mode == modeForm:
		if in := m.focusedInput(); in != nil {
			*in, cmd = in.Update(msg)
		}
	}
	return m, cmd
}

// ---- form screen -----------------------------------------------------------

// isQuitKey reports whether a key both arms and confirms the dirty-quit
// prompt on the form screen. Any key that quits must also be excluded from
// clearing confirmQuit, or a repeat press re-arms forever instead of quitting.
func isQuitKey(k string) bool {
	switch k {
	case "esc", "ctrl+c", "ctrl+q":
		return true
	}
	return false
}

func (m model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if isQuitKey(key) {
		if m.dirty() && !m.confirmQuit {
			m.confirmQuit = true // View shows the confirm prompt
			return m, nil
		}
		return m, tea.Quit
	}
	if m.confirmOverwrite {
		switch key {
		case "y", "Y":
			// The y authorises this one attempt only. If it fails for any
			// other reason (size, validation, setup, I/O), the error must
			// show instead of the prompt, and a later ctrl+s must check
			// drift and ask again rather than overwrite silently.
			m.confirmOverwrite = false
			m.forceSave = true
			m = m.save()
			m.forceSave = false
			return m, nil
		default:
			m.confirmOverwrite = false
			m.forceSave = false
			m.status = "Not saved — the file on disk was left as it is"
			return m, nil
		}
	}
	m.confirmQuit = false
	switch key {
	case "ctrl+s":
		return m.save(), nil
	case "ctrl+e":
		// $EDITOR on a copy of the whole config file: the way to reach the
		// raw tier the UI doesn't edit (fileedit.go).
		return m.startFileEdit()
	case "up", "shift+tab":
		m.setFocus(m.focus - 1)
		m.status = ""
		return m, nil
	case "down", "tab":
		m.setFocus(m.focus + 1)
		m.status = ""
		return m, nil
	case "left":
		m.cycle(-1)
		return m, nil
	case "right":
		m.cycle(1)
		return m, nil
	case "enter":
		// Entering a screen clears the form's transient status AND its error:
		// sub-screens render errMsg too (ctrl+s works everywhere), so a stale
		// form error must not follow the user in.
		switch f := m.field(); {
		case isListField(f):
			m.listField = f
			m.listCur = 0
			m.mode = modeList
			m.status = ""
			m.errMsg = ""
			if f == fEnv {
				m.probeCredentialIdentity()
			}
		case f == fVolumeData:
			return m.openVolumes(), nil
		case f == fSkills:
			m.skillCur = 0
			m.mode = modeSkills
			m.status = ""
			m.errMsg = ""
		case isTextField(f):
			return m.openText(f), textarea.Blink
		case f == fWorktreeSibling:
			m.wtSibling = !m.wtSibling
		case f == fSkipQuestions:
			m.skipQuestions = !m.skipQuestions
		case f == fSeedPrefs:
			m.seedPrefsSel = wrap(m.seedPrefsSel+1, len(seedPrefsOpts))
		}
		return m, nil
	}
	if in := m.focusedInput(); in != nil {
		var cmd tea.Cmd
		*in, cmd = in.Update(msg)
		return m, cmd
	}
	return m, nil
}

// focusedInput returns a pointer to the textinput.Model backing the currently
// focused field, or nil when the focused field isn't a single-line text input.
// This is the one place that maps "focused field" to "the textinput.Model to
// route keys/cursor-movement to" — everything that needs to drive a text input
// (arrow-key cycling, non-key routing in Update, the form's key fallback) goes
// through it so fBase and fWorktreeBase behave identically.
func (m *model) focusedInput() *textinput.Model {
	switch m.field() {
	case fBase:
		return &m.ti
	case fWorktreeBase:
		return &m.wtBase
	default:
		return nil
	}
}

func (m *model) cycle(dir int) {
	switch m.field() {
	case fWorktreeSibling:
		m.wtSibling = !m.wtSibling
	case fSkipQuestions:
		m.skipQuestions = !m.skipQuestions
	case fSeedPrefs:
		m.seedPrefsSel = wrap(m.seedPrefsSel+dir, len(seedPrefsOpts))
	case fTemplate:
		m.tmplSel = m.skipDisabled(m.tmplOpts, wrap(m.tmplSel+dir, len(m.tmplOpts)), dir)
		m.tmplStored = m.tmplOpts[m.tmplSel] == noneOption
		*m = m.reinherit()
	case fExtends:
		m.extSel = wrap(m.extSel+dir, len(m.extOpts))
		*m = m.reinherit()
	case fAgent:
		m.agentSel = m.skipDisabled(m.agentOpts, wrap(m.agentSel+dir, len(m.agentOpts)), dir)
		m.agentStored = m.agentOpts[m.agentSel] == noneOption
	case fEngine:
		m.engineSel = wrap(m.engineSel+dir, len(m.engineOpts))
		m.engineStored = m.engineOpts[m.engineSel] == "auto"
	default:
		if in := m.focusedInput(); in != nil {
			*in, _ = in.Update(tea.KeyMsg{Type: keyArrow(dir)})
		}
	}
}

// skipDisabled advances from start along dir until a non-disabled option or
// a full wrap (then returns start). "none" is always selectable.
func (m model) skipDisabled(opts []string, start, dir int) int {
	if len(opts) == 0 {
		return start
	}
	if dir == 0 {
		dir = 1
	}
	i := start
	for n := 0; n < len(opts); n++ {
		name := opts[i]
		if name == noneOption || m.optDisabled(name) == "" {
			return i
		}
		i = wrap(i+dir, len(opts))
	}
	return start
}

// optProv / optDisabled look up catalog provenance for template/agent options.
// Both go through Lookup, which expands aliases: a name that resolves to a
// loadable package is NEVER disabled, even when a same-named problem row
// exists — a protected-name local `claude` dir must not grey out the valid
// bundled `claude` option (sibling-keyed problem rows shadow nothing).
func (m model) optProv(name string) string {
	if m.inh.Catalog == nil || name == "" || name == noneOption {
		return ""
	}
	if ent, ok := m.inh.Catalog.Lookup(name); ok {
		// Bundled is the unmarked default — suffixing every stock option
		// "bundled (devel)" adds words, not information. Only exceptional
		// provenance (a fork, a local path, an installed package) changes
		// the trust posture enough to earn a label on the picker line; the
		// skills screen and `byre skill inspect` keep full provenance.
		if ent.Provenance == packages.ProvBundled {
			return ""
		}
		return ent.ProvenanceLabel()
	}
	return ""
}

func (m model) optDisabled(name string) string {
	if m.inh.Catalog == nil || name == "" || name == noneOption {
		return ""
	}
	ent, ok := m.inh.Catalog.Lookup(name)
	if !ok {
		return ""
	}
	switch ent.Provenance {
	case packages.ProvInvalid, packages.ProvConflict:
		if ent.Reason != "" {
			return ent.Reason
		}
		return string(ent.Provenance)
	}
	return ""
}

func (m model) field() fieldID { return m.order[m.focus] }

func (m *model) setFocus(i int) {
	m.focus = wrap(i, len(m.order))
	m.ti.Blur()
	m.wtBase.Blur()
	if in := m.focusedInput(); in != nil {
		in.Focus()
	}
}

// ---- rendering -------------------------------------------------------------

func (m model) View() string {
	var v string
	switch m.mode {
	case modeList:
		v = m.viewList()
	case modeItem:
		v = m.viewItem()
	case modeMenu:
		v = m.viewMenu()
	case modeVolumes:
		v = m.viewVolumes()
	case modeText:
		v = m.viewText()
	case modeSkills:
		v = m.viewSkills()
	case modeCredPass:
		v = m.viewCredPass()
	case modeCredRekey:
		v = m.viewCredRekey()
	case modeCredText:
		v = m.viewCredText()
	case modeCredUnlock:
		v = m.viewCredUnlock()
	default:
		v = m.viewForm()
	}
	return clipLines(clipHeight(v, m.height), m.width)
}

// clipHeight windows the view vertically when it exceeds the terminal,
// keeping the ▸ cursor row AND the frame's footer on screen. The inline
// bubbletea renderer can't scroll: a frame taller than the terminal silently
// pushes the TOP rows off (found live 2026-07-12: the --global form's extra
// section cropped the title on short terminals). Every screen ends with its
// status/confirm banner and key help — the dirty-quit confirmation lives
// there (the clear-volume confirm too), so the footer is pinned visible and
// only the body above it scrolls. Clipped content is never silent: a dim marker row
// names each hidden direction, and moving the cursor scrolls the window.
func clipHeight(s string, height int) string {
	max := height - 1 // the inline renderer keeps one row for itself
	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}
	pin := len(lines) - footerStart(lines)
	bodyMax := max - pin
	if bodyMax < 4 && pin > 1 && max >= 5 {
		// A tall footer must not disable clipping wholesale. Pinning the
		// whole footer left bodyMax < 4 at 10 rows, so the frame went out
		// unclipped and the terminal dropped the TOP rows -- title, ▸ cursor
		// and all, silently; the cursor kept moving but nothing on screen
		// said so ("absurd height" turned out to start at 10, a real split
		// pane). Give up footer rows instead, topmost first -- the tail is
		// what carries the key help and the confirm banners -- until the
		// body can follow the cursor again.
		pin = max - 4
		if pin < 1 {
			pin = 1
		}
		bodyMax = max - pin
	}
	if bodyMax < 4 {
		return s // genuinely absurd (a handful of rows): let the terminal cope
	}
	tail := lines[len(lines)-pin:]
	body := lines[:len(lines)-pin]

	focus := 0
	for i, l := range body {
		if strings.Contains(l, "▸") {
			focus = i
			break
		}
	}
	start := 0
	if focus > start+bodyMax-3 {
		start = focus - (bodyMax - 3) // keep the cursor clear of the bottom edge
	}
	if start+bodyMax > len(body) {
		start = len(body) - bodyMax
	}
	if start < 0 {
		start = 0
	}
	out := append([]string{}, body[start:start+bodyMax]...)
	if start > 0 {
		out[0] = dimStyle.Render("··· (more above)")
	}
	if start+bodyMax < len(body) {
		out[len(out)-1] = dimStyle.Render("··· (more below)")
	}
	return strings.Join(append(out, tail...), "\n")
}

// footerStart is where the pinned footer begins: the first blank separator
// within the frame's final rows (every screen sets its footer — status or
// confirm banner, optional warnings, path, key help — off with a blank
// line; a multi-line confirm makes the footer taller, so the pin is sized
// by looking, not by a fixed count). Capped so a pathological tail can't
// eat the whole window; no separator found falls back to the last 4 rows.
func footerStart(lines []string) int {
	const maxPin = 8
	from := len(lines) - maxPin
	if from < 0 {
		from = 0
	}
	for i := from; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			return i // include the separator: the visual gap survives
		}
	}
	if len(lines) > 4 {
		return len(lines) - 4
	}
	return 0
}

// errLine renders an error/validation message wrapped to the terminal width
// as REAL newline-separated lines. clipLines truncates any longer line
// (deliberately: soft-wrapped lines break the row accounting), which cut
// long messages off mid-word at the pane edge — and error messages echo
// user input, so their length is unbounded.
func (m model) errLine(msg string) string {
	// Error messages echo user input, so they get the same data-vs-terminal
	// strip the list rows do -- before the style wrap, and unbounded input is
	// exactly where a smuggled control sequence would ride. PER LINE, like
	// proseBlock: validation remedies are deliberately multiline (the BYRE_
	// refusal carries its run_args remedy on its own line), and a whole-text
	// strip ate the newlines and ran remedy into refusal -- the same trap as
	// proseBlock's first version, generalized only after a reviewer caught it
	// again.
	lines := strings.Split(msg, "\n")
	for i, l := range lines {
		lines[i] = packages.EscapeTerminal(l)
	}
	msg = strings.Join(lines, "\n")
	if m.width > 0 {
		return errTextStyle.Render(ansi.Wrap("✗ "+msg, m.width, ""))
	}
	return errTextStyle.Render("✗ " + msg)
}

// clipLines truncates every rendered line to the terminal width (ANSI-aware).
// The inline bubbletea renderer counts the lines it drew to repaint them; a
// line that WRAPS breaks that accounting and strands stale rows from the
// previous frame on screen (found live 2026-07-08: a long Egress summary row
// left the form row above it behind on the item-editor screen). The "…" tail
// makes the clipping visible — same language as clipHeight's "··· (more
// above)" markers — instead of content silently ending at the edge.
func clipLines(s string, width int) string {
	if width <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m model) viewForm() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", focusStyle.Render(packages.EscapeTerminal(m.title)))
	// The one-line total-exposure summary: what the box actually gets across
	// all layers + skills, in the same words develop prints at launch. It
	// describes the NEXT launch throughout; the live-box note labels that,
	// rather than re-scoping the line to a box this editor cannot change.
	headline := "exposure: " + m.exposureNow().Line()
	if m.liveNote != "" {
		headline += " · " + m.liveNote
	}
	fmt.Fprintf(&b, "%s\n\n", dimStyle.Render(headline))

	focusedField := m.field()
	for _, s := range m.sections {
		fmt.Fprintf(&b, "%s\n", m.sectionRule(s.title))
		for _, f := range s.fields {
			focused := f == focusedField
			cursor := "  "
			if focused {
				cursor = cursorStyle.Render("▸ ")
			}
			label := fmt.Sprintf("%-*s", labelWidth, fieldLabel(f))
			if focused {
				label = focusStyle.Render(label)
			}
			fmt.Fprintf(&b, "%s%s : %s\n", cursor, label, m.renderValue(f, focused))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n")
	switch {
	case m.confirmOverwrite:
		b.WriteString(errStyle.Render("● This file changed on disk since you opened it — overwrite it with what's on screen? (y/N)"))
	case m.confirmQuit:
		b.WriteString(errStyle.Render("● Unsaved changes — press esc/^q/^c again to discard, or ctrl+s to save"))
	case m.errMsg != "":
		b.WriteString(m.errLine(m.errMsg))
	case m.dirty():
		b.WriteString(errStyle.Render("● Unsaved changes") + dimStyle.Render("  (ctrl+s to save)"))
	case m.status != "":
		b.WriteString(statusNote(m.status))
	default:
		b.WriteString(dimStyle.Render("No unsaved changes"))
	}
	b.WriteString("\n")

	b.WriteString("\n" + dimStyle.Render("Saves to: "+packages.EscapeTerminal(m.filePath)))
	b.WriteString("\n" + helpLine("↑↓", "move", "←→", "change", "↵", "open", "^s", "save", "^e", "$EDITOR", "^q", "quit"))
	return b.String()
}

// sectionRule renders a section header as a rule filled toward the terminal
// width — the section name in the accent color, its description and the
// dashes dim. Structure without borders: full boxes would eat width and
// fight clipHeight's blank-separator footer detection.
func (m model) sectionRule(title string) string {
	name, desc, cut := strings.Cut(title, " — ")
	t := accentStyle.Render(name)
	if cut {
		t += dimStyle.Render(" — " + desc)
	}
	// "─ " (one dash) puts the section name at column 2, flush with the
	// field labels below — a two-dash prefix left the name one column off
	// the keys, which read as misalignment (field-report 2026-07-17).
	line := dimStyle.Render("─ ") + t
	w := m.width
	if w > 76 {
		w = 76 // a full-width rule on an ultrawide terminal is a smear, not structure
	}
	if fill := w - ansi.StringWidth("─ "+title+" "); fill > 0 {
		line += " " + dimStyle.Render(strings.Repeat("─", fill))
	}
	return line
}

func (m model) renderValue(f fieldID, focused bool) string {
	switch f {
	case fBase:
		if focused {
			return m.ti.View()
		}
		if v := strings.TrimSpace(m.ti.Value()); v != "" {
			return v
		}
		return dimStyle.Render("(defaults to " + gen.DefaultBase + ")")
	case fSkipQuestions:
		box := "[ ]"
		if m.skipQuestions {
			box = "[x]"
		}
		// The credentials clause is UNCONDITIONAL. It used to appear only once
		// the box was ticked, so the consequence that matters was invisible at
		// the moment of deciding -- the reader saw "without asking" and had to
		// opt in to learn what would stop being asked.
		s := box + " configure new projects from these answers without asking" +
			dimStyle.Render("  (including the shared-credentials answer, which grants)")
		if focused {
			s = focusStyle.Render(s)
		}
		return s
	case fSharedAuth:
		s := m.sharedAuthLine()
		if focused {
			s += dimStyle.Render("  (read-only — the first-run question writes this)")
		}
		return s
	case fSeedPrefs:
		s := renderSeg(seedPrefsOpts, m.seedPrefsSel, focused)
		// The perishability is the whole shape of this feature and belongs
		// where the choice is made: the seed only ever fires into a volume that
		// does not exist yet, so ticking it on a project whose agent volume is
		// already there does nothing and never will (the runner leaves a
		// diverged volume alone).
		s += dimStyle.Render("  copies the agent's curated prefs into a volume being CREATED — an existing one is left alone")
		if m.seedPrefsSel == seedPrefsInherit {
			if lower := m.lowerNow().SeedPrefs; lower != nil {
				s += dimStyle.Render(fmt.Sprintf("  (inherited: %s)", boolWord(*lower)))
			}
		}
		return s
	case fWorktreeSibling:
		box := "[ ]"
		if m.wtSibling {
			box = "[x]"
		}
		s := box + " sibling of repo"
		if focused {
			s += dimStyle.Render("  (←/→ or enter to toggle)")
		}
		return s
	case fWorktreeBase:
		if m.wtSibling {
			return dimStyle.Render("(using sibling)")
		}
		if focused {
			return m.wtBase.View()
		}
		if v := strings.TrimSpace(m.wtBase.Value()); v != "" {
			return v
		}
		return dimStyle.Render("(unset — byre worktree will refuse)")
	case fTemplate:
		return m.renderPick(m.tmplOpts, m.tmplSel, focused)
	case fExtends:
		s := m.renderPick(m.extOpts, m.extSel, focused)
		// The full resolved chain, root-first, whenever picking a parent pulls
		// in ancestors — the pointer names one layer; the merge takes them all.
		if chain := m.chainNow(); len(chain) > 1 {
			names := make([]string, len(chain))
			for i, nl := range chain {
				names[i] = nl.Name
			}
			s += dimStyle.Render("  (chain: " + strings.Join(names, " -> ") + ")")
		} else if len(m.inh.LayerNames) == 0 && m.extendsNow() == "" {
			s += dimStyle.Render("  (no layers on this machine — byre layer new <name>)")
		}
		return s
	case fAgent:
		return m.renderPick(m.agentOpts, m.agentSel, focused)
	case fEngine:
		return renderSeg(m.engineOpts, m.engineSel, focused)
	case fVolumeData:
		s := "view / delete / clear" // an action row, not an empty value — don't dim it
		if focused {
			s += dimStyle.Render("  (enter)")
		}
		return s
	case fSkills:
		// Count EFFECTIVE state, same as the skills screen's checkboxes: raw
		// layer entries include `!name` removal markers (not enabled skills)
		// and miss inherited-on skills entirely.
		n := 0
		for _, e := range m.skillEntries() {
			if e.on() {
				n++
			}
		}
		s := dimStyle.Render("(none)")
		if n > 0 {
			s = fmt.Sprintf("%d enabled", n)
		}
		if focused {
			s += dimStyle.Render("  (enter to choose)")
		}
		return s
	case fRunArgs, fDockerfilePre, fDockerfilePost:
		n := len(nonEmptyLines(m.textValue(f)))
		s := dimStyle.Render("(none)")
		if n == 1 {
			s = "1 line"
		} else if n > 1 {
			s = fmt.Sprintf("%d lines", n)
		}
		if focused {
			s += dimStyle.Render("  (enter to edit)")
		}
		return s
	default:
		// List fields count EFFECTIVE state, like the Skills summary: what the
		// box actually gets, with the inherited/skill share dimmed beside it.
		eff, inherited, fromSkills, offered := rowCounts(m.fieldRows(f))
		// Env and Egress count by IDENTITY (distinct key; normalized door),
		// not by row, so these summaries and the exposure line cannot
		// disagree about one thing named by two layers. Offered keeps
		// rowCounts' number either way (egress doors declared-but-closed).
		switch f {
		case fEnv:
			eff, inherited, fromSkills = m.envCounts()
		case fEgress:
			eff, inherited, fromSkills = m.egressCounts()
		}
		s := dimStyle.Render("(none)")
		if eff > 0 {
			s = fmt.Sprintf("%d %s", eff, fieldNoun(f, eff))
			var parts []string
			if inherited > 0 {
				parts = append(parts, fmt.Sprintf("%d inherited", inherited))
			}
			if fromSkills > 0 {
				parts = append(parts, fmt.Sprintf("%d from skills", fromSkills))
			}
			if len(parts) > 0 {
				s += dimStyle.Render("  (" + strings.Join(parts, ", ") + ")")
			}
		}
		// Offered doors are closed, so they never count as effective — but
		// discovery must not depend on entering the screen (ADR 0020).
		if offered > 0 {
			s += dimStyle.Render(fmt.Sprintf("  — %d offered", offered))
		}
		// Egress is declarative: unless a posture arms the allowlist, nothing
		// enforces it — config must not look armed when it isn't (ADR 0019).
		// open-denylist counts as unarmed here: its network is open and only
		// the closures bite (ADR 0030).
		if f == fEgress && eff > 0 && !config.PostureEnforcesAllowlist(m.postureNow()) {
			if m.postureNow() == "" {
				s += dimStyle.Render("  — unenforced (no firewall skill)")
			} else {
				s += dimStyle.Render("  — unenforced (network open; !closures still bite)")
			}
		}
		if focused {
			s += dimStyle.Render("  (enter to edit)")
		}
		return s
	}
}

// renderSeg renders a segmented picker: every option is bracketed, the chosen
// one is reverse-video (a monochrome-safe, non-color emphasis).
func renderSeg(opts []string, sel int, focused bool) string {
	parts := make([]string, len(opts))
	for i, o := range opts {
		seg := "[" + o + "]"
		if i == sel {
			if focused {
				seg = selFocus.Render(seg)
			} else {
				seg = selStyle.Render(seg)
			}
		}
		parts[i] = seg
	}
	return strings.Join(parts, " ")
}

// renderPick is renderSeg plus provenance dimming and disabled-with-reason
// for the selected option (template/agent pickers).
func (m model) renderPick(opts []string, sel int, focused bool) string {
	parts := make([]string, len(opts))
	for i, o := range opts {
		seg := "[" + o + "]"
		if m.optDisabled(o) != "" {
			// Disabled options stay visible but dimmed (not reverse-video even
			// when selected -- cycle skips them so selection should not land).
			seg = dimStyle.Render(seg)
		} else if i == sel {
			if focused {
				seg = selFocus.Render(seg)
			} else {
				seg = selStyle.Render(seg)
			}
		}
		parts[i] = seg
	}
	s := strings.Join(parts, " ")
	if sel >= 0 && sel < len(opts) {
		o := opts[sel]
		if p := m.optProv(o); p != "" {
			s += dimStyle.Render("  " + p)
		}
		if d := m.optDisabled(o); d != "" {
			s += dimStyle.Render("  (" + d + ")")
		}
	}
	return s
}

// appendPickerProblems adds catalog INVALID/conflict names of kind to
// opts (agentsOnly: only LooksLikeAgent skill rows). Disabled problem rows sit
// before the none/inherit meta-choices so inherit remains the final selectable
// and displayed option.
func appendPickerProblems(opts []string, cat *packages.Catalog, kind packages.Kind, agentsOnly bool) []string {
	if cat == nil {
		return opts
	}
	seen := map[string]bool{}
	for _, o := range opts {
		seen[o] = true
	}
	var problems []string
	for _, ent := range cat.ListProblemRows(kind) {
		// The agent picker only lists skill problem rows whose primary carries
		// an [agent] table (LooksLikeAgent, set at ingest) — a broken plain
		// skill doesn't belong in the agent picker.
		if agentsOnly && !ent.LooksLikeAgent {
			continue
		}
		name := ent.DisplayName()
		if name == "" {
			name = ent.ID
		}
		if seen[name] || seen[ent.ID] {
			continue
		}
		seen[name] = true
		problems = append(problems, name)
	}
	insert := len(opts)
	for i, o := range opts {
		if o == noneOption || isInheritRow(o) {
			insert = i
			break
		}
	}
	out := make([]string, 0, len(opts)+len(problems))
	out = append(out, opts[:insert]...)
	out = append(out, problems...)
	return append(out, opts[insert:]...)
}

// ---- cursor-list plumbing ----------------------------------------------------
//
// The list-style screens (list fields, volumes, skills) share one cursor idiom:
// up/down move with wraparound, and the selected row gets a "▸ " marker with
// bold emphasis. cursorMove and cursorLine are that idiom, extracted.

// cursorMove applies an up/down navigation key to a cursor over n rows, wrapping
// at the ends. ok reports whether key was a navigation key at all; over zero
// rows the cursor stays put.
func cursorMove(key string, cur, n int) (newCur int, ok bool) {
	switch key {
	case "up", "shift+tab":
		if n > 0 {
			cur = wrap(cur-1, n)
		}
		return cur, true
	case "down", "tab":
		if n > 0 {
			cur = wrap(cur+1, n)
		}
		return cur, true
	}
	return cur, false
}

// cursorLine renders one row of a cursor list: the selected row gets the "▸ "
// marker and bold emphasis, the rest a plain two-space indent.
func cursorLine(selected bool, line string) string {
	if selected {
		return cursorStyle.Render("▸ ") + focusStyle.Render(line)
	}
	return "  " + line
}

// crumb renders a sub-screen title with a dim breadcrumb back to the session
// title (which file this edits) — orientation two screens deep, the same job
// the form's "Saves to:" line does on the root screen.
func (m model) crumb(screen string) string {
	return focusStyle.Render(screen) + dimStyle.Render("  ·  "+packages.EscapeTerminal(m.title))
}

// helpLine renders the footer key help from key/verb pairs: keys at normal
// intensity, verbs faint — scannable, not a uniform grey smear.
func helpLine(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+" "+dimStyle.Render(pairs[i+1]))
	}
	return strings.Join(parts, dimStyle.Render(" · "))
}

// packedHelp is helpLine packed into as many lines as width needs, breaking
// only between entries, so no entry is cut off at the pane edge.
func packedHelp(width int, pairs ...string) string {
	var lines []string
	var line []string
	for i := 0; i+1 < len(pairs); i += 2 {
		next := append(append([]string{}, line...), pairs[i], pairs[i+1])
		if len(line) > 0 && ansi.StringWidth(helpLine(next...)) > width {
			lines = append(lines, helpLine(line...))
			next = []string{pairs[i], pairs[i+1]}
		}
		line = next
	}
	return strings.Join(append(lines, helpLine(line...)), "\n")
}

// statusNote renders a transient status line: the save confirmation gets its
// own green (the state the eye checks most often), everything else stays dim.
func statusNote(s string) string {
	// The paint funnel for every m.status assignment -- statuses echo row
	// values and provenance, and stripping HERE covers the sites a
	// per-assignment sweep kept missing (two rounds running).
	s = packages.EscapeTerminal(s)
	if s == savedStatus {
		return okStyle.Render(s)
	}
	return dimStyle.Render(s)
}

// subFooterNote is the status/error line the sub-screens show above their key
// help. The form's footer owns the rich save/dirty banner; ctrl+s works from
// every screen, so its outcome — a save error especially — must be visible
// where it was pressed, not wait for the user to happen back to the form.
func (m model) subFooterNote() string {
	if m.errMsg != "" {
		return m.errLine(m.errMsg)
	}
	if m.status != "" {
		return statusNote(m.status)
	}
	return ""
}

func contains(opts []string, v string) bool { return slices.Contains(opts, v) }

// indexOf maps a missing value to option 0 rather than -1: the callers all
// feed a select cursor, and every current value is preserved as an option
// before lookup, so a miss (a future regression) lands on a safe row instead
// of an out-of-range cursor.
func indexOf(opts []string, v string) int {
	if i := slices.Index(opts, v); i >= 0 {
		return i
	}
	return 0
}

func keyArrow(dir int) tea.KeyType {
	if dir < 0 {
		return tea.KeyLeft
	}
	return tea.KeyRight
}

// sharedAuthLine renders [defaults].shared_auth read-only: which companion
// each agent's stored answer names, and -- the reason the row exists at all --
// whether that name still matches a skill claiming the pairing. A stored pick
// is a NAME, and this is the only surface a user can read one from without
// opening the file; the next new project applies it (or, with skip_questions,
// applies it unasked), so "this says claude-shared-auth and nothing here is
// claude-shared-auth any more" must be visible before that happens.
//
// Read-only because the answer is a consent the picker takes, once, with the
// machine-wide credential consequence stated. A picker row here would author
// that consent from a screen that never asks the question.
func (m model) sharedAuthLine() string {
	pref := m.base.StoredSharedAuth()
	if pref.Empty() {
		return dimStyle.Render("(nothing stored — answered per box when a new project is set up)")
	}
	agents := make([]string, 0, len(pref.Pick)+len(pref.Yes))
	for a := range pref.Pick {
		agents = append(agents, a)
	}
	agents = append(agents, pref.Yes...)
	sort.Strings(agents)

	parts := make([]string, 0, len(agents)+1)
	// The pre-2026-07-28 top-level spelling: parseable, retired, migrated by
	// the next save — the same warning develop/status print lands here, on
	// the row that owns the key (P0/P6; the retired top-level shared_auth
	// spelling, ADR 0049).
	if !m.base.SharedAuthLegacy.Empty() {
		parts = append(parts,
			warnStyle.Render("⚠ legacy top-level shared_auth — the next save moves it under [defaults]"))
	}
	for _, a := range agents {
		pick := pref.CompanionPick(a)
		if pick == "" {
			// A legacy yes-inclination: an answer with no companion named, so
			// there is nothing to check and nothing to apply unasked.
			// Parse-only state since 2026-08-23 (the array-shaped shared_auth
			// compat path, ADR 0049) — the warning the other surfaces print
			// lands here too, on the row that owns the key.
			parts = append(parts, packages.EscapeTerminal(a)+" → yes"+
				warnStyle.Render("  ⚠ legacy entry (no companion recorded) — the next save drops it; "+config.SharedAuthReRecordRemedy))
			continue
		}
		row := packages.EscapeTerminal(a) + " → " + packages.EscapeTerminal(pick)
		// The ONE owner of "does this stored pick still name a companion"
		// (skills.SharedAuthPickLive): this row and the two apply paths must
		// not disagree about a grant.
		if !skills.SharedAuthPickLive(m.inh.Catalog, a, pick) {
			row += warnStyle.Render("  ⚠ " + onboard.StalePickNotice(packages.EscapeTerminal(pick)))
		}
		parts = append(parts, row)
	}
	return strings.Join(parts, dimStyle.Render(" · "))
}

// boolWord renders an inherited tri-state value in the picker's own words, so
// the inherit row and the explicit rows read from one vocabulary.
func boolWord(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func wrap(i, n int) int {
	if n == 0 {
		return 0
	}
	return ((i % n) + n) % n
}
