package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/thangkes/cmdex/internal/store"
)

// The backup buttons in Settings write one part of the library, plain or
// sealed, and the file reads back as that part.
func TestWriteBackupPart(t *testing.T) {
	a := maskApp(t)
	if _, err := a.store.AddNote("remember the router", ""); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, tc := range []struct{ part, pw string }{{"notes", ""}, {"commands", ""}, {"notes", "long enough pw"}, {"", ""}} {
		file := filepath.Join(dir, tc.part+tc.pw+".json")
		if err := a.writeBackup(file, tc.pw, tc.part); err != nil {
			t.Fatal(err)
		}
		pv, err := a.InspectImport(file, tc.pw)
		if err != nil {
			t.Fatal(err)
		}
		if pv.Part != tc.part || pv.Sealed != (tc.pw != "") {
			t.Fatalf("%+v: read back as part %q sealed %v", tc, pv.Part, pv.Sealed)
		}
		if tc.part == "commands" && pv.Notes != 0 || tc.part == "notes" && (pv.Notes != 1 || pv.Commands != 0) {
			t.Fatalf("%+v: wrong contents %+v", tc, pv)
		}
		if tc.part != "" {
			if _, err := a.ImportFrom(file, true, tc.pw); err != store.ErrPartReplace {
				t.Fatalf("%+v: replace allowed: %v", tc, err)
			}
		}
		if st, _ := os.Stat(file); st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
			t.Fatalf("backup readable by others: %v", st.Mode())
		}
	}
	if err := a.writeBackup(filepath.Join(dir, "x.json"), "", "other"); err == nil {
		t.Fatal("unknown part accepted")
	}
}
