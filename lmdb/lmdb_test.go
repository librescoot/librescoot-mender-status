// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2026 Librescoot Contributors

package lmdb

import (
	"fmt"
	"testing"
)

// testdata/fixture.mdb is written by testdata/gen.c: a two-level tree (branch
// root over seven leaves) whose newer meta page supersedes artifact-name.
const fixture = "testdata/fixture.mdb"

func TestGetFixture(t *testing.T) {
	db, err := Open(fixture)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"artifact-name":    "fixture-2",
		"standalone-state": `{"Version":1,"ArtifactName":"fixture-2","InState":"Before_ArtifactCommit_Enter"}`,
	}
	for i := 0; i < 500; i++ {
		want[fmt.Sprintf("key-%04d", i)] = fmt.Sprintf("value-%04d-padding-padding-padding", i)
	}

	for k, v := range want {
		got, err := db.Get(k)
		if err != nil {
			t.Errorf("Get(%q): %v", k, err)
			continue
		}
		if string(got) != v {
			t.Errorf("Get(%q) = %q, want %q", k, got, v)
		}
	}

	for _, k := range []string{"", "a", "key-", "key-0250x", "key-9999", "zzz"} {
		if _, err := db.Get(k); err == nil {
			t.Errorf("Get(%q) succeeded, want error", k)
		}
	}
}
