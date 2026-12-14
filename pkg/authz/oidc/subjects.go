package oidc

import (
	"os"
	"strings"
	"sync"
	"time"
)

// The admin subject list (docs/00 §23; provisional answer to docs/09 A-70,
// bead adc-mee item 19): ConfigMap AdminsConfigMap in the console namespace,
// key AdminsKey, one ID token sub per line, mounted into the console as a
// file. The chart (C9) renders it from auth.adminSubjects.
const (
	AdminsConfigMap = "adc-admins"
	AdminsKey       = "subjects"
)

// SubjectList answers whether a subject is in the admin subject list.
type SubjectList interface {
	Contains(sub string) bool
}

// StaticSubjects is a fixed admin subject list.
type StaticSubjects []string

// Contains implements SubjectList.
func (s StaticSubjects) Contains(sub string) bool {
	for _, x := range s {
		if x == sub {
			return true
		}
	}
	return false
}

// ParseSubjects parses the content of the subjects key: one subject per
// line; surrounding white space and blank lines are ignored.
func ParseSubjects(content string) StaticSubjects {
	var out StaticSubjects
	for _, line := range strings.Split(content, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// SubjectsFile is the admin subject list read from the mounted file. It is
// re-read when the file's modification time or size changes (the kubelet
// updates a mounted ConfigMap in place), so an edit of the ConfigMap applies
// without a restart. A file that cannot be read is an empty list (nobody is
// admin by the list).
type SubjectsFile struct {
	path string

	mu      sync.Mutex
	modTime time.Time
	size    int64
	list    StaticSubjects
	read    bool
}

// NewSubjectsFile returns the list kept in the file at path.
func NewSubjectsFile(path string) *SubjectsFile { return &SubjectsFile{path: path} }

// Contains implements SubjectList.
func (f *SubjectsFile) Contains(sub string) bool {
	return f.current().Contains(sub)
}

func (f *SubjectsFile) current() StaticSubjects {
	f.mu.Lock()
	defer f.mu.Unlock()
	fi, err := os.Stat(f.path)
	if err != nil {
		f.list, f.read = nil, false
		return nil
	}
	if f.read && fi.ModTime().Equal(f.modTime) && fi.Size() == f.size {
		return f.list
	}
	b, err := os.ReadFile(f.path)
	if err != nil {
		f.list, f.read = nil, false
		return nil
	}
	f.list, f.modTime, f.size, f.read = ParseSubjects(string(b)), fi.ModTime(), fi.Size(), true
	return f.list
}
