// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2026 Librescoot Contributors

package lmdb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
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
		if _, err := db.Get(k); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) = %v, want ErrNotFound", k, err)
		}
	}
}

func TestGetCorrupt(t *testing.T) {
	orig, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	db, err := newDB(orig)
	if err != nil {
		t.Fatal(err)
	}
	root := int(db.root) * pageSize
	ptr := func(d []byte, page, i int) int {
		return int(binary.LittleEndian.Uint16(d[page+pageHeaderSize+i*2:]))
	}
	// "artifact-name" is the lowest key, so it lives under branch node 0.
	firstLeaf := func(d []byte) int {
		return int(binary.LittleEndian.Uint32(d[root+ptr(d, root, 0):])) * pageSize
	}

	tests := map[string]func([]byte) []byte{
		"pb_lower past page end": func(d []byte) []byte {
			binary.LittleEndian.PutUint16(d[root+8:], 0xffff)
			return d
		},
		"branch node offset past page end": func(d []byte) []byte {
			binary.LittleEndian.PutUint16(d[root+pageHeaderSize:], pageSize-4)
			return d
		},
		"branch key overruns page": func(d []byte) []byte {
			binary.LittleEndian.PutUint16(d[root+ptr(d, root, 1)+6:], 0xffff)
			return d
		},
		"child page beyond file": func(d []byte) []byte {
			binary.LittleEndian.PutUint32(d[root+ptr(d, root, 0):], 0xfffffff0)
			return d
		},
		"branch cycle": func(d []byte) []byte {
			binary.LittleEndian.PutUint32(d[root+ptr(d, root, 0):], db.root)
			return d
		},
		"torn page header": func(d []byte) []byte {
			binary.LittleEndian.PutUint32(d[firstLeaf(d):], 99)
			return d
		},
		"leaf data overruns page": func(d []byte) []byte {
			leaf := firstLeaf(d)
			binary.LittleEndian.PutUint16(d[leaf+ptr(d, leaf, 0)+2:], 0xffff)
			return d
		},
		"file truncated inside root": func(d []byte) []byte {
			return d[:root+100]
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			d := mutate(append([]byte(nil), orig...))
			db, err := newDB(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Get("artifact-name"); !errors.Is(err, ErrCorrupt) {
				t.Errorf("Get = %v, want ErrCorrupt", err)
			}
		})
	}
}
