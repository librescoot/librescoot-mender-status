# mender-status

A pure-Go tool to read Mender update status directly from the LMDB database.

This tool provides read-only access to Mender's internal state, including the `standalone-state` key which is not exposed via `mender-update show-*` commands. This is useful for monitoring update progress without side effects.

## Features

- Pure Go implementation - no CGO, no external dependencies
- Reads LMDB database directly using proper B+tree traversal
- Correctly handles LMDB's MVCC to read current (not stale) data
- Shows committed artifact name
- Detects update in progress and shows state details
- Provides recommended actions based on current state

## Building

```bash
# Build for ARM (default, for MDB/DBC)
make build

# Build for current host
make build-host
```

## Usage

```bash
# Default path: /data/mender/mender-store
mender-status

# Custom path
mender-status /path/to/mender-store
```

## Example Output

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

AGPL-3.0-or-later
