// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2025 Librescoot Contributors

// Package mender provides read-only access to Mender update status.
package mender

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/librescoot/librescoot-mender-status/lmdb"
)

// DefaultDBPath is the default location of the Mender database.
const DefaultDBPath = "/data/mender/mender-store"

// StandaloneState represents the state of a standalone update in progress.
type StandaloneState struct {
	Version                  int               `json:"Version"`
	ArtifactName             string            `json:"ArtifactName"`
	ArtifactGroup            string            `json:"ArtifactGroup"`
	PayloadTypes             []string          `json:"PayloadTypes"`
	ArtifactTypeInfoProvides map[string]string `json:"ArtifactTypeInfoProvides"`
	ArtifactClearsProvides   []string          `json:"ArtifactClearsProvides"`
	InState                  string            `json:"InState"`
	Failed                   bool              `json:"Failed"`
	RolledBack               bool              `json:"RolledBack"`
}

// Status represents the current Mender update status.
type Status struct {
	// CommittedArtifact is the name of the currently committed artifact.
	CommittedArtifact string

	// UpdateInProgress is true if an update is currently in progress.
	UpdateInProgress bool

	// State contains details about the update in progress (nil if no update).
	State *StandaloneState

	// Provides contains artifact metadata (may be nil if not available).
	Provides map[string]string
}

// Known update states
const (
	StateBeforeArtifactCommitEnter  = "Before_ArtifactCommit_Enter"
	StateInStateArtifactCommitEnter = "InState_ArtifactCommit_Enter"
	StateArtifactCommitLeave        = "ArtifactCommit_Leave"
	StateBeforeArtifactCommitLeave  = "Before_ArtifactCommit_Leave"
)

// NeedsCommit returns true if the update is waiting for a commit.
func (s *Status) NeedsCommit() bool {
	if s.State == nil {
		return false
	}
	return s.State.InState == StateBeforeArtifactCommitEnter ||
		s.State.InState == StateInStateArtifactCommitEnter
}

// IsCleaningUp returns true if the update is in cleanup phase.
func (s *Status) IsCleaningUp() bool {
	if s.State == nil {
		return false
	}
	return s.State.InState == StateArtifactCommitLeave ||
		s.State.InState == StateBeforeArtifactCommitLeave
}

// Reader provides read-only access to Mender status.
type Reader struct {
	db *lmdb.DB
}

// NewReader creates a new Mender status reader.
func NewReader(dbPath string) (*Reader, error) {
	db, err := lmdb.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open mender database: %w", err)
	}
	return &Reader{db: db}, nil
}

// NewReaderDefault creates a new reader using the default database path.
func NewReaderDefault() (*Reader, error) {
	return NewReader(DefaultDBPath)
}

// ReadStatus reads the current Mender status.
func (r *Reader) ReadStatus() (*Status, error) {
	status := &Status{}

	data, err := r.db.Get("artifact-name")
	switch {
	case err == nil:
		status.CommittedArtifact = string(data)
	case !errors.Is(err, lmdb.ErrNotFound):
		return nil, fmt.Errorf("failed to read artifact-name: %w", err)
	}

	data, err = r.db.Get("standalone-state")
	switch {
	case err == nil:
		var state StandaloneState
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, fmt.Errorf("failed to parse standalone-state: %w", err)
		}
		status.UpdateInProgress = true
		status.State = &state
	case !errors.Is(err, lmdb.ErrNotFound):
		return nil, fmt.Errorf("failed to read standalone-state: %w", err)
	}

	// Get provides
	if data, err := r.db.Get("artifact-provides"); err == nil {
		var provides map[string]string
		if err := json.Unmarshal(data, &provides); err == nil {
			status.Provides = provides
		}
	}

	return status, nil
}

// GetArtifactName returns the committed artifact name.
func (r *Reader) GetArtifactName() (string, error) {
	data, err := r.db.Get("artifact-name")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// GetStandaloneState returns the standalone state if an update is in progress.
// Returns nil if no update is in progress.
func (r *Reader) GetStandaloneState() (*StandaloneState, error) {
	data, err := r.db.Get("standalone-state")
	if errors.Is(err, lmdb.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var state StandaloneState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to parse standalone-state: %w", err)
	}
	return &state, nil
}

// GetProvides returns the artifact provides metadata.
func (r *Reader) GetProvides() (map[string]string, error) {
	data, err := r.db.Get("artifact-provides")
	if err != nil {
		return nil, err
	}

	var provides map[string]string
	if err := json.Unmarshal(data, &provides); err != nil {
		return nil, fmt.Errorf("failed to parse artifact-provides: %w", err)
	}
	return provides, nil
}

// IsUpdateInProgress returns true if an update is currently in progress.
func (r *Reader) IsUpdateInProgress() bool {
	_, err := r.db.Get("standalone-state")
	return err == nil
}
