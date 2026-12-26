package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// dbServiceBinary is the executable `bracelet-ci up` starts alongside Redis
// and Postgres.
const dbServiceBinary = "bracelet-db-service"

// envDBServiceBin lets an operator point at the binary explicitly.
const envDBServiceBin = "BRACELET_DB_SERVICE_BIN"

// legacyDBServicePath is where earlier builds looked for the binary. It is
// still honoured, last, so an existing install keeps working untouched.
var legacyDBServicePath = "/home/parthsharma/bracelet-cicd/bin/bracelet-db-service"

// errDBServiceNotFound is returned when no candidate resolves.
var errDBServiceNotFound = errors.New(
	"could not find " + dbServiceBinary +
		": set " + envDBServiceBin +
		", put it next to bracelet-ci, or add it to PATH")

// resolveDBServicePath finds the bracelet-db-service binary for `up`.
func resolveDBServicePath() (string, error) {
	exe, _ := os.Executable()
	return resolveDBService(exe, os.Getenv, exec.LookPath)
}

// resolveDBService resolves in order: explicit env override, next to the
// running executable, PATH, then the legacy absolute path.
func resolveDBService(exePath string, getenv func(string) string, lookPath func(string) (string, error)) (string, error) {
	if p := getenv(envDBServiceBin); p != "" {
		if !isExecutableFile(p) {
			return "", fmt.Errorf("%s is set to %q, which is not an executable file", envDBServiceBin, p)
		}
		return p, nil
	}
	if exePath != "" {
		candidate := filepath.Join(filepath.Dir(exePath), dbServiceBinary)
		if isExecutableFile(candidate) {
			return candidate, nil
		}
	}
	if p, err := lookPath(dbServiceBinary); err == nil && p != "" {
		return p, nil
	}
	if isExecutableFile(legacyDBServicePath) {
		return legacyDBServicePath, nil
	}
	return "", errDBServiceNotFound
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}
