// SPDX-License-Identifier: AGPL-3.0-or-later OR CC-BY-NC-SA-4.0
// Copyright (C) 2025 Librescoot Contributors

package main

import (
	"fmt"
	"os"

	"github.com/librescoot/librescoot-mender-status/mender"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version") {
		fmt.Printf("mender-status %s\n", version)
		os.Exit(0)
	}

	dbPath := mender.DefaultDBPath
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}

	reader, err := mender.NewReader(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}

	status, err := reader.ReadStatus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read status: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Mender Update Status")
	fmt.Println("======================================================================")

	if status.CommittedArtifact != "" {
		fmt.Printf("\nCommitted artifact: %s\n", status.CommittedArtifact)
	}

	if status.UpdateInProgress {
		fmt.Println("\n⚠️  UPDATE IN PROGRESS")
		fmt.Printf("\n  State: %s\n", status.State.InState)
		fmt.Printf("  Installing: %s\n", status.State.ArtifactName)
		fmt.Printf("  Failed: %v\n", status.State.Failed)
		fmt.Printf("  Rolled back: %v\n", status.State.RolledBack)

		fmt.Println("\n  Recommended action:")
		switch {
		case status.NeedsCommit():
			fmt.Println("    Run: mender-update commit")
		case status.IsCleaningUp():
			fmt.Println("    Update is finishing up (in cleanup state)")
		case status.State.Failed:
			fmt.Println("    Check logs - update failed")
		default:
			fmt.Println("    Run: mender-update resume")
		}
	} else {
		fmt.Println("\n✓ No update in progress (IDLE)")
	}

	if len(status.Provides) > 0 {
		fmt.Println("\nArtifact provides (sample):")
		count := 0
		for k, v := range status.Provides {
			if count >= 3 {
				fmt.Printf("  ... and %d more\n", len(status.Provides)-3)
				break
			}
			if len(v) > 60 {
				v = v[:60] + "..."
			}
			fmt.Printf("  %s = %s\n", k, v)
			count++
		}
	}

	fmt.Println("\n======================================================================")
}
