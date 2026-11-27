package isolation

import (
	"os"
	"path/filepath"
	"testing"
)

// A file whose name is not valid UTF-8 (Linux takes any bytes) keeps its name
// through the changeset an apply reads, which is JSON (#99). Each case was
// seen on 6f5e7e4 with the copy backend: an add landed under another name, an
// edit was refused as a conflict the person never made, a delete did nothing,
// and two such names became one file. Every one answered applied, but the
// edit, which was refused.
func TestNameNotUTF8SurvivesApply(t *testing.T) {
	const name, other = "caf\xe9.txt", "caf\xff.txt"
	write := func(t *testing.T, p, c string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Skipf("this file system refuses a name that is not UTF-8: %v", err)
		}
	}
	cases := []struct {
		label  string
		folder map[string]string             // the folder before the session
		turn   func(t *testing.T, dir string) // what the turn does in the copy
		want   map[string]string             // the folder after the apply: name -> content, "" for none
	}{
		{"add", map[string]string{"keep.txt": "k"},
			func(t *testing.T, dir string) { write(t, filepath.Join(dir, name), "new") },
			map[string]string{name: "new"}},
		{"edit", map[string]string{"keep.txt": "k", name: "v1"},
			func(t *testing.T, dir string) { write(t, filepath.Join(dir, name), "v2") },
			map[string]string{name: "v2"}},
		{"delete", map[string]string{"keep.txt": "k", name: "v1"},
			func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			},
			map[string]string{name: ""}},
		{"two names", map[string]string{"keep.txt": "k"},
			func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, name), "one")
				write(t, filepath.Join(dir, other), "two")
			},
			map[string]string{name: "one", other: "two"}},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			src := t.TempDir()
			fixture(t, src, c.folder)
			b, s := open(t, Copy, src)
			c.turn(t, s.Dir)
			if _, err := b.Checkpoint(s, "t1"); err != nil {
				t.Fatal(err)
			}
			applied, err := applyIn(t, s, src, Base, "t1")
			if err != nil {
				t.Fatalf("apply: %v (files %q)", err, applied.Files)
			}
			for n, want := range c.want {
				got, err := os.ReadFile(filepath.Join(src, n))
				switch {
				case want == "" && err == nil:
					t.Errorf("%q is still in the folder after the turn deleted it", n)
				case want != "" && string(got) != want:
					t.Errorf("%q in the folder: %q, want %q", n, got, want)
				}
			}
			entries, _ := os.ReadDir(src)
			for _, e := range entries {
				if _, ok := c.want[e.Name()]; !ok && e.Name() != "keep.txt" {
					t.Errorf("the folder holds %q, a name the turn never made", e.Name())
				}
			}
		})
	}
}
