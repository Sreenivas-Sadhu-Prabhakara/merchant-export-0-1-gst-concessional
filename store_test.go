package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/merchant-export-0-1-gst-concessional/internal/concession"
)

// A damaged data file must never open as an empty register: that would read
// as "nothing nearing day 90".
func TestDamagedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"empty": "", "cut-off": `{"settings":{"warnDays":15},"entries":[{"v":"msme654-entry-v1","seq":1`, "not json": "hello", "null": "null", "no register": "{}", "another program's": `{"bundles":[]}`} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s file opened", name)
		}
	}
}

func TestMissingFileStartsEmptyAndWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Read(func(b *concession.Book) {
		if len(b.Entries) != 0 {
			t.Error("new register not empty")
		}
	})
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("opening created the file")
	}
}

// A refused write changes neither memory nor disk.
func TestRefusedWriteLeavesFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(b *concession.Book) error { b.Settings.WarnDays = 7; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	err := s.Write(func(b *concession.Book) error {
		b.Settings.WarnDays = 30
		return errors.New("refused")
	})
	if err == nil {
		t.Fatal("expected the error back")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("refused write changed the file")
	}
	s.Read(func(b *concession.Book) {
		if b.Settings.WarnDays != 7 {
			t.Errorf("refused write changed memory: %d", b.Settings.WarnDays)
		}
	})
}
