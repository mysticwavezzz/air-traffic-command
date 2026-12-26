package facility

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	atcres "github.com/mmp/vice/resources/atc"
)

// Registered airports are added only when asked for, and never replace one
// that ships with the program unless that is asked for too.
func TestExtend(t *testing.T) {
	t.Cleanup(func() { more.dir, more.ids, more.over = "", nil, false })
	b, err := atcres.FS.ReadFile("facilities/kric.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, id := range []string{"KRIC", "KZZZ", ".history"} {
		os.MkdirAll(filepath.Join(dir, id), 0o755)
		if id[0] != '.' {
			os.WriteFile(filepath.Join(dir, id, "facility.json"), b, 0o644)
		}
	}
	if slices.Contains(Builtins(), "KZZZ") || Extra("KZZZ") != "" {
		t.Error("an airport is there that nobody asked for")
	}
	if err := Extend(dir, false); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(Builtins(), "KZZZ") || Extra("kzzz") == "" || Extra("KRIC") != "" {
		t.Error("extended:", Builtins(), Extra("KZZZ"), Extra("KRIC"))
	}
	if _, err := Builtin("KZZZ"); err != nil {
		t.Error(err)
	}
	if err := Extend(dir, true); err != nil || Extra("KRIC") == "" {
		t.Error("over:", err, Extra("KRIC"))
	}
	if Extend(t.TempDir(), false) == nil {
		t.Error("an empty directory was accepted")
	}
}
