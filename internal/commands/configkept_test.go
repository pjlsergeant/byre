package commands

import (
	"errors"
	"strings"
	"testing"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/hostexec"
)

// Every temp file the editor kept reaches the user as one line naming its
// path: on a normal quit, and on the error return too.
func TestConfigEditorNamesEveryKeptCopy(t *testing.T) {
	for name, runErr := range map[string]error{"quit": nil, "error": errors.New("terminal went away")} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("BYRE_HOME", t.TempDir())
			kept := []string{"/tmp/byre-config-1.toml", "/tmp/byre-env-2.txt"}
			old := runConfigEditor
			t.Cleanup(func() { runConfigEditor = old })
			runConfigEditor = func(_, _ string, _ config.Config, _, _, _ []string, _ map[string]string, _ configui.Inherited, _ configui.VolumeAdmin, _ configui.CredentialAdmin, _ configui.Target, _ func() error, _ func(func() error) error, _ hostexec.Roots, _ string) (configui.Result, error) {
				return configui.Result{Kept: kept}, runErr
			}
			s, _, stderr := testStreams("", true)
			err := Config(s, t.TempDir(), true, "")
			if !errors.Is(err, runErr) {
				t.Fatalf("Config = %v, want %v", err, runErr)
			}
			for _, p := range kept {
				if !strings.Contains(stderr.String(), EditorKeptCopyNote+" "+p+"\n") {
					t.Errorf("no kept-copy line for %s:\n%s", p, stderr)
				}
			}
		})
	}
}
