// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025 LibreScoot Contributors

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/librescoot/librescoot-mender-status/lmdb"
)

var version = "dev"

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

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version") {
		fmt.Printf("mender-status %s\n", version)
		os.Exit(0)
	}

	dbPath := "/data/mender/mender-store"
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}

	db, err := lmdb.Open(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Mender Update Status")
	fmt.Println("======================================================================")

	// Get committed artifact
	if artifactName, err := db.Get("artifact-name"); err == nil {
		fmt.Printf("\nCommitted artifact: %s\n", string(artifactName))
	}

	// Check for update in progress
	if stateData, err := db.Get("standalone-state"); err == nil {
		var state StandaloneState
		if err := json.Unmarshal(stateData, &state); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to parse state data: %v\n", err)
		} else {
			fmt.Println("\n⚠️  UPDATE IN PROGRESS")
			fmt.Printf("\n  State: %s\n", state.InState)
			fmt.Printf("  Installing: %s\n", state.ArtifactName)
			fmt.Printf("  Failed: %v\n", state.Failed)
			fmt.Printf("  Rolled back: %v\n", state.RolledBack)

			fmt.Println("\n  Recommended action:")
			switch {
			case state.InState == "Before_ArtifactCommit_Enter" || state.InState == "InState_ArtifactCommit_Enter":
				fmt.Println("    Run: mender-update commit")
			case state.InState == "ArtifactCommit_Leave" || state.InState == "Before_ArtifactCommit_Leave":
				fmt.Println("    Update is finishing up (in cleanup state)")
			case state.Failed:
				fmt.Println("    Check logs - update failed")
			default:
				fmt.Println("    Run: mender-update resume")
			}
		}
	} else {
		fmt.Println("\n✓ No update in progress (IDLE)")
	}

	// Show a sample of provides
	if providesData, err := db.Get("artifact-provides"); err == nil {
		var provides map[string]string
		if err := json.Unmarshal(providesData, &provides); err == nil {
			fmt.Println("\nArtifact provides (sample):")
			count := 0
			for k, v := range provides {
				if count >= 3 {
					fmt.Printf("  ... and %d more\n", len(provides)-3)
					break
				}
				if len(v) > 60 {
					v = v[:60] + "..."
				}
				fmt.Printf("  %s = %s\n", k, v)
				count++
			}
		}
	}

	fmt.Println("\n======================================================================")
}
