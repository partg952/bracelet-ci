package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func writeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func noLookPath(string) (string, error) { return "", os.ErrNotExist }

func TestResolveDBServicePrefersEnvOverride(t *testing.T) {
	dir := t.TempDir()
	bin := writeExecutable(t, dir, "custom-db-service")
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, dbServiceBinary) // would be found next; env must win

	got, err := resolveDBService(exe, func(string) string { return bin }, noLookPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != bin {
		t.Fatalf("got %q, want %q", got, bin)
	}
}

func TestResolveDBServiceRejectsBadEnvOverride(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, dbServiceBinary)

	if _, err := resolveDBService(exe, func(string) string { return filepath.Join(dir, "nope") }, noLookPath); err == nil {
		t.Fatal("expected an error for a missing env override")
	}
}

func TestResolveDBServiceNextToExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, "bracelet-ci")
	want := writeExecutable(t, dir, dbServiceBinary)

	got, err := resolveDBService(exe, func(string) string { return "" }, noLookPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveDBServiceFallsBackToPath(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, "bracelet-ci")
	pathDir := t.TempDir()
	want := writeExecutable(t, pathDir, dbServiceBinary)

	got, err := resolveDBService(exe, func(string) string { return "" }, func(string) (string, error) { return want, nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveDBServiceFallsBackToLegacyPath(t *testing.T) {
	old := legacyDBServicePath
	t.Cleanup(func() { legacyDBServicePath = old })

	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, "bracelet-ci")
	legacyDBServicePath = writeExecutable(t, t.TempDir(), dbServiceBinary)

	got, err := resolveDBService(exe, func(string) string { return "" }, noLookPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != legacyDBServicePath {
		t.Fatalf("got %q, want %q", got, legacyDBServicePath)
	}
}

func TestResolveDBServiceNotFound(t *testing.T) {
	old := legacyDBServicePath
	t.Cleanup(func() { legacyDBServicePath = old })
	legacyDBServicePath = filepath.Join(t.TempDir(), "absent")

	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, "bracelet-ci")

	if _, err := resolveDBService(exe, func(string) string { return "" }, noLookPath); err == nil {
		t.Fatal("expected an error when nothing resolves")
	}
}

func TestResolveDBServiceIgnoresNonExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bracelet-ci")
	writeExecutable(t, dir, "bracelet-ci")
	if err := os.WriteFile(filepath.Join(dir, dbServiceBinary), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := legacyDBServicePath
	t.Cleanup(func() { legacyDBServicePath = old })
	legacyDBServicePath = filepath.Join(dir, "absent")

	if _, err := resolveDBService(exe, func(string) string { return "" }, noLookPath); err == nil {
		t.Fatal("expected an error for a non-executable file")
	}
}
