// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2026 Librescoot Contributors

package mender

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/librescoot/librescoot-mender-status/lmdb"
)

const fixture = "../lmdb/testdata/fixture.mdb"

func TestReadStatusFixture(t *testing.T) {
	r, err := NewReader(fixture)
	if err != nil {
		t.Fatal(err)
	}
	status, err := r.ReadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.CommittedArtifact != "fixture-2" || !status.UpdateInProgress || !status.NeedsCommit() {
		t.Errorf("ReadStatus = %+v, state %+v", status, status.State)
	}
}

func TestReadStatusCorrupt(t *testing.T) {
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	// Both meta pages survive but every tree page is cut off.
	path := filepath.Join(t.TempDir(), "mender-store")
	if err := os.WriteFile(path, data[:3*4096], 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := NewReader(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadStatus(); !errors.Is(err, lmdb.ErrCorrupt) {
		t.Errorf("ReadStatus = %v, want ErrCorrupt", err)
	}
	if _, err := r.GetStandaloneState(); !errors.Is(err, lmdb.ErrCorrupt) {
		t.Errorf("GetStandaloneState = %v, want ErrCorrupt", err)
	}
}
