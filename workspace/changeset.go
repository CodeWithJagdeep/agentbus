package workspace

import (
	"encoding/json"
	"errors"
	"sort"
	"unicode/utf8"
)

// Changeset is what a session's copy holds at one checkpoint that differs
// from the copy's base: each such file as the base held it and as the
// checkpoint holds it. The runner makes one at the end of each turn and
// keeps it in the control plane's blob store; an apply compares two of the
// same session (Between), so it needs neither the copy nor its runner.
type Changeset struct {
	// Space: the session's copy, by its id on its runner. Two changesets
	// can be compared only when they name the same space.
	Space string `json:"space"`
	// Checkpoint: the checkpoint it describes, by name.
	Checkpoint string `json:"checkpoint"`
	// Snapshot: the base's snapshot id, when every file of the base was
	// hashed; empty on the local fast path, which does not hash the base.
	Snapshot string `json:"snapshot,omitempty"`
	// Files, sorted by path.
	Files []FileChange `json:"files"`
	// Truncated: the copy had more files than a checkpoint holds, so the
	// changeset cannot be applied.
	Truncated bool `json:"truncated,omitempty"`
}

// FileChange is one file of a Changeset. Base nil: the base did not hold it;
// Now nil: the checkpoint does not.
//
// Path is the name's own bytes, which on Linux need not be UTF-8. A changeset
// reaches the folder side as JSON, and encoding/json writes U+FFFD for each
// byte that is not, so such a name would be read back as another one: an add
// written under it, an edit refused as a conflict, a delete that does nothing
// (#99, seen on 6f5e7e4). Such a path is also written as path_raw, its bytes,
// and a reader takes path_raw over path. A UTF-8 name is written as before,
// and a changeset written before path_raw reads as it did.
type FileChange struct {
	Path string
	Base *File
	Now  *File
}

// fileChangeJSON is FileChange as it is written.
type fileChangeJSON struct {
	Path    string `json:"path"`
	PathRaw []byte `json:"path_raw,omitempty"`
	Base    *File  `json:"base,omitempty"`
	Now     *File  `json:"now,omitempty"`
}

func (f FileChange) MarshalJSON() ([]byte, error) {
	j := fileChangeJSON{Path: f.Path, Base: f.Base, Now: f.Now}
	if !utf8.ValidString(f.Path) {
		j.PathRaw = []byte(f.Path)
	}
	return json.Marshal(j)
}

func (f *FileChange) UnmarshalJSON(b []byte) error {
	var j fileChangeJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	*f = FileChange{Path: j.Path, Base: j.Base, Now: j.Now}
	if j.PathRaw != nil {
		f.Path = string(j.PathRaw)
	}
	return nil
}

// Step is one file an apply changes: the folder must hold From (nil: no file
// there), or already To, and it is made To (nil: removed).
type Step struct {
	Path     string
	From, To *File
}

// ErrNotComparable: two changesets of different copies.
var ErrNotComparable = errors.New("workspace: the changesets are of different copies")

// Between is what turns the folder from as at from into as at to: every
// file whose state differs, sorted by path. A nil from is the base itself.
// Both must be of the same copy, and to must not be truncated.
func Between(from, to *Changeset) ([]Step, error) {
	if to == nil || (from != nil && from.Space != to.Space) {
		return nil, ErrNotComparable
	}
	type pair struct{ from, to *File }
	states := map[string]*pair{}
	if from != nil {
		for _, f := range from.Files {
			// A path only from changed: to holds it as the base did.
			states[f.Path] = &pair{from: f.Now, to: f.Base}
		}
	}
	for _, f := range to.Files {
		p, ok := states[f.Path]
		if !ok {
			// A path only to changed: from holds it as the base did.
			states[f.Path] = &pair{from: f.Base, to: f.Now}
			continue
		}
		p.to = f.Now
	}
	var out []Step
	for path, p := range states {
		if SameFile(p.from, p.to) {
			continue
		}
		out = append(out, Step{Path: path, From: p.from, To: p.to})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// SameFile says a and b are the same file state: both absent, or the same
// content and mode, as a checkpoint diff compares them.
func SameFile(a, b *File) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Hash == b.Hash && a.Mode == b.Mode
}
