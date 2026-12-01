// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2025 Librescoot Contributors

// Package lmdb provides a minimal read-only LMDB database reader.
// This is a pure-Go implementation that reads LMDB files directly
// without requiring the lmdb C library or any external tools.
package lmdb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

const (
	pageSize   = 4096
	pBranch    = 0x01
	pLeaf      = 0x02
	pOverflow  = 0x04
	pMeta      = 0x08
	lmdbMagic  = 0xBEEFC0DE
)

// DB represents an open LMDB database (read-only).
type DB struct {
	data []byte
	root uint32
}

// Open opens an LMDB database file for reading.
// The database is read entirely into memory.
func Open(path string) (*DB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read database: %w", err)
	}

	if len(data) < 2*pageSize {
		return nil, fmt.Errorf("database file too small")
	}

	// Read both meta pages and find the current one (higher txnID)
	meta0, err := readMetaPage(data, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to read meta page 0: %w", err)
	}

	meta1, err := readMetaPage(data, pageSize)
	if err != nil {
		return nil, fmt.Errorf("failed to read meta page 1: %w", err)
	}

	// Use the meta page with higher transaction ID
	meta := meta0
	if meta1.txnID > meta0.txnID {
		meta = meta1
	}

	return &DB{
		data: data,
		root: meta.root,
	}, nil
}

type metaPage struct {
	magic   uint32
	version uint32
	txnID   uint64
	root    uint32
}

func readMetaPage(data []byte, offset int) (*metaPage, error) {
	if len(data) < offset+pageSize {
		return nil, fmt.Errorf("insufficient data for meta page")
	}

	buf := data[offset : offset+pageSize]

	// LMDB meta page layout (32-bit):
	// offset 12: mm_magic (4 bytes)
	// offset 16: mm_version (4 bytes)
	// offset 20: mm_address (4 bytes)
	// offset 24: mm_mapsize (4 bytes)
	// offset 28: mm_dbs[0] - 28 bytes (free DB)
	// offset 56: mm_dbs[1] - 28 bytes (main DB)
	//   offset 80: md_root of main DB (4 bytes)
	// offset 84: mm_last_pg (4 bytes)
	// offset 88: mm_txnid (8 bytes)

	magic := binary.LittleEndian.Uint32(buf[12:16])
	if magic != lmdbMagic {
		return nil, fmt.Errorf("invalid LMDB magic: 0x%08x", magic)
	}

	return &metaPage{
		magic:   magic,
		version: binary.LittleEndian.Uint32(buf[16:20]),
		root:    binary.LittleEndian.Uint32(buf[80:84]),
		txnID:   binary.LittleEndian.Uint64(buf[88:96]),
	}, nil
}

// Get retrieves the value for a key from the database.
func (db *DB) Get(key string) ([]byte, error) {
	return db.findValue([]byte(key))
}

func (db *DB) findValue(keyBytes []byte) ([]byte, error) {
	pageNum := db.root

	for {
		if pageNum == 0 || int(pageNum)*pageSize >= len(db.data) {
			return nil, fmt.Errorf("invalid page number: %d", pageNum)
		}

		pageOffset := int(pageNum) * pageSize
		pageData := db.data[pageOffset : pageOffset+pageSize]

		// Page header structure:
		// - mp_pgno: 4 bytes (offset 0)
		// - mp_pad: 2 bytes (offset 4)
		// - mp_flags: 2 bytes (offset 6)
		// - pb_lower: 2 bytes (offset 8)
		// - pb_upper: 2 bytes (offset 10)
		flags := binary.LittleEndian.Uint16(pageData[6:8])
		lower := binary.LittleEndian.Uint16(pageData[8:10])

		if flags&pLeaf != 0 {
			return db.searchLeafPage(pageData, lower, keyBytes)
		} else if flags&pBranch != 0 {
			var err error
			pageNum, err = db.searchBranchPage(pageData, lower, keyBytes)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("unexpected page type: 0x%x", flags)
		}
	}
}

func (db *DB) searchLeafPage(pageData []byte, lower uint16, keyBytes []byte) ([]byte, error) {
	// Node pointers start at offset 12
	// pb_lower indicates end of node pointer area
	numKeys := (int(lower) - 12) / 2

	for i := 0; i < numKeys; i++ {
		nodeOffset := binary.LittleEndian.Uint16(pageData[12+i*2:])

		if int(nodeOffset) >= pageSize || nodeOffset < 12 {
			continue
		}

		nodeData := pageData[nodeOffset:]
		if len(nodeData) < 8 {
			continue
		}

		// MDB_node structure:
		// - mn_lo: 2 bytes (data size low)
		// - mn_hi: 2 bytes (data size high)
		// - mn_flags: 2 bytes
		// - mn_ksize: 2 bytes
		// - key: ksize bytes
		// - data: ((mn_hi << 16) | mn_lo) bytes
		dataLo := binary.LittleEndian.Uint16(nodeData[0:2])
		dataHi := binary.LittleEndian.Uint16(nodeData[2:4])
		keySize := binary.LittleEndian.Uint16(nodeData[6:8])
		dataSize := (uint32(dataHi) << 16) | uint32(dataLo)

		if len(nodeData) < 8+int(keySize)+int(dataSize) {
			continue
		}

		nodeKey := nodeData[8 : 8+keySize]

		if bytes.Equal(nodeKey, keyBytes) {
			value := make([]byte, dataSize)
			copy(value, nodeData[8+keySize:8+keySize+uint16(dataSize)])
			return value, nil
		}
	}

	return nil, fmt.Errorf("key not found")
}

// searchBranchPage returns the child of the last node whose key is <= keyBytes.
// Node 0 has an implicit lowest key and is never compared.
func (db *DB) searchBranchPage(pageData []byte, lower uint16, keyBytes []byte) (uint32, error) {
	numKeys := (int(lower) - 12) / 2
	if numKeys < 1 {
		return 0, fmt.Errorf("empty branch page")
	}

	var childPage uint32
	for i := 0; i < numKeys; i++ {
		nodeOffset := binary.LittleEndian.Uint16(pageData[12+i*2:])
		if int(nodeOffset) < 12 || int(nodeOffset)+8 > pageSize {
			return 0, fmt.Errorf("branch node %d offset %d out of range", i, nodeOffset)
		}
		nodeData := pageData[nodeOffset:]

		// Branch node: pgno (4 bytes) + flags (2 bytes) + ksize (2 bytes) + key
		pgno := binary.LittleEndian.Uint32(nodeData[0:4])
		if i > 0 {
			keySize := int(binary.LittleEndian.Uint16(nodeData[6:8]))
			if 8+keySize > len(nodeData) {
				return 0, fmt.Errorf("branch node %d key overruns page", i)
			}
			if bytes.Compare(nodeData[8:8+keySize], keyBytes) > 0 {
				break
			}
		}
		childPage = pgno
	}

	return childPage, nil
}
