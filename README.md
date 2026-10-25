# mender-status

A pure-Go library and CLI tool to read Mender update status directly from the LMDB database.

Part of the [Librescoot](https://librescoot.org/) open-source platform.

This provides read-only access to Mender's internal state, including the `standalone-state` key which is not exposed via `mender-update show-*` commands.

## Features

- Pure Go implementation - no CGO, no external dependencies
- Reads LMDB database directly using proper B+tree traversal
- Correctly handles LMDB's MVCC to read current (not stale) data
- Reusable library for other services
- CLI tool for manual inspection

## Library Usage

### High-level API (mender package)

```go
import "github.com/librescoot/librescoot-mender-status/mender"

// Create a reader
reader, err := mender.NewReaderDefault()
// or: reader, err := mender.NewReader("/custom/path/mender-store")

// Read full status
status, err := reader.ReadStatus()
if status.UpdateInProgress {
    fmt.Printf("Installing: %s\n", status.State.ArtifactName)
    fmt.Printf("State: %s\n", status.State.InState)

    if status.NeedsCommit() {
        // Update is waiting for commit after reboot
    }
}

// Or use individual methods
if reader.IsUpdateInProgress() {
    state, _ := reader.GetStandaloneState()
    // ...
}

artifactName, _ := reader.GetArtifactName()
provides, _ := reader.GetProvides()
```

### Low-level API (lmdb package)

```go
import "github.com/librescoot/librescoot-mender-status/lmdb"

db, err := lmdb.Open("/data/mender/mender-store")
if err != nil {
    // handle error
}

// Read any key from the database
value, err := db.Get("standalone-state")
value, err := db.Get("artifact-name")
value, err := db.Get("artifact-provides")
```

## CLI Tool

### Building

```bash
# Build for ARM (default, for MDB/DBC)
make build

# Build for current host
make build-host
```

### Usage

```bash
# Default path: /data/mender/mender-store
mender-status

# Custom path
mender-status /path/to/mender-store

# Version
mender-status --version
```

### Example Output

When idle:
```
Mender Update Status
======================================================================

Committed artifact: release-nightly-20251211T024757

✓ No update in progress (IDLE)

Artifact provides (sample):
  rootfs-image.version = release-nightly-20251211T024757
  artifact_name = release-nightly-20251211T024757
  ... and 6 more

======================================================================
```

When update is in progress:
```
Mender Update Status
======================================================================

Committed artifact: release-nightly-20251211T024757

⚠️  UPDATE IN PROGRESS

  State: Before_ArtifactCommit_Enter
  Installing: release-nightly-20251222T024757
  Failed: false
  Rolled back: false

  Recommended action:
    Run: mender-update commit

======================================================================
```

## License

Original Librescoot code in this repository is available, at your option, under
[AGPL-3.0-or-later](LICENSE) or [CC-BY-NC-SA-4.0](LICENSE.CC-BY-NC-SA-4.0).
Third-party code retains its existing license.

The maintainers reserve the right to grant separate licenses for commercial distribution; please contact the maintainers to discuss commercial licensing.

[![AGPL v3][agpl-image]][agpl-3.0]

[agpl-3.0]: https://www.gnu.org/licenses/agpl-3.0.en.html
[agpl-image]: https://www.gnu.org/graphics/agplv3-88x31.png
