package workspace

import (
	"encoding/json"
	"testing"
)

// A changeset keeps a file's name byte for byte through JSON (#99): a name
// that is not UTF-8 comes back as itself, a UTF-8 name is written exactly as
// before path_raw, and a changeset written before path_raw reads as it did.
func TestFileChangeNameThroughJSON(t *testing.T) {
	now := &File{Size: 1, Mode: 0o644, ModTime: 5, Hash: "h"}
	for _, name := range []string{"caf\xe9.txt", "n\xff/x.go", "plain.txt", "café.txt", `a"b\c.txt`} {
		b, err := json.Marshal(FileChange{Path: name, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		var back FileChange
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		if back.Path != name || back.Now == nil || *back.Now != *now || back.Base != nil {
			t.Errorf("%q came back as %+v from %s", name, back, b)
		}
	}
	// A UTF-8 name: the same bytes the struct tags wrote before path_raw.
	b, _ := json.Marshal(FileChange{Path: "café.txt", Now: now})
	if want := `{"path":"café.txt","now":{"size":1,"mode":420,"mtime":5,"sha256":"h"}}`; string(b) != want {
		t.Errorf("a UTF-8 name is written as %s, want %s", b, want)
	}
	// A changeset from before path_raw.
	var old Changeset
	if err := json.Unmarshal([]byte(`{"space":"s","checkpoint":"t1","files":[{"path":"a.txt","base":{"size":1,"mode":420,"mtime":5,"sha256":"h"}}]}`), &old); err != nil {
		t.Fatal(err)
	}
	if len(old.Files) != 1 || old.Files[0].Path != "a.txt" || old.Files[0].Base == nil || old.Files[0].Now != nil {
		t.Errorf("an older changeset reads as %+v", old)
	}
}
