package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/optical-shop-spectacle-rx-lens-lab/internal/optical"
)

// Trap 23: a damaged file must never open as an empty book.
func TestDamagedFileRefused(t *testing.T) {
	for name, content := range map[string]string{
		"empty":   "",
		"cut off": `{"customers":[{"id":"C-0001","name":"Asha`,
		"null":    "null\n",
		"garbage": "not json",
	} {
		path := filepath.Join(t.TempDir(), "d-data.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s: opened", name)
		} else if !strings.Contains(err.Error(), path) {
			t.Errorf("%s: error does not name the file: %v", name, err)
		}
	}
}

func TestMissingFileStartsEmptyAndWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new-data.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening created the file")
	}
	s.Read(func(b *optical.Book) {
		if len(b.Customers) != 0 {
			t.Fatal("not empty")
		}
	})
}

// A refused change leaves memory and disk as they were.
func TestFailedWriteChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w-data.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(b *optical.Book) error { b.Settings.Country = "IN"; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	err := s.Write(func(b *optical.Book) error {
		b.Settings.ShopName = "changed"
		return errors.New("refused")
	})
	if err == nil {
		t.Fatal("no error")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("disk changed")
	}
	s.Read(func(b *optical.Book) {
		if b.Settings.ShopName != "" {
			t.Fatal("memory changed")
		}
	})
}

// Review bug: valid JSON that is not this tool's book ("{}", another tool's
// data file) opened as an empty book, and the first save overwrote it.
func TestForeignFileRefused(t *testing.T) {
	for name, content := range map[string]string{
		"empty object":     "{}",
		"null lists":       `{"customers":null,"prescriptions":null,"jobs":null}`,
		"another tool's":   `{"settings":{"currency":"INR"},"entries":[{"seq":1,"kind":"patient"}]}`,
		"one list missing": `{"settings":{},"customers":[],"prescriptions":[],"next":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "f-data.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: opened, or error does not name the file: %v", name, err)
		}
	}
	// A book this tool saved, even an empty one, still opens.
	path := filepath.Join(t.TempDir(), "ok-data.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(b *optical.Book) error { b.Settings.Country = "IN"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatalf("own empty book refused: %v", err)
	}
}
