// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2025 Librescoot Contributors

// Package lmdb provides a minimal read-only LMDB database reader.
// This is a pure-Go implementation that reads LMDB files directly
// without requiring the lmdb C library or any external tools.
package lmdb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

// The layout constants describe a 32-bit LMDB build, as written on the scooters.
const (
	pageSize       = 4096
	pageHeaderSize = 12
	nodeHeaderSize = 8
	pBranch        = 0x01
	pLeaf          = 0x02
	pOverflow      = 0x04
	pMeta          = 0x08
	fBigData       = 0x01 // node value lives on overflow pages
	lmdbMagic      = 0xBEEFC0DE
	invalidPage    = 0xFFFFFFFF // md_root of an empty database
	maxDepth       = 32         // LMDB's own cursor stack limit
)

var (
	ErrNotFound    = errors.New("key not found")
	ErrCorrupt     = errors.New("corrupt database")
	ErrUnsupported = errors.New("unsupported value encoding")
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
	return newDB(data)
}

func newDB(data []byte) (*DB, error) {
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

// Get retrieves the value for a key from the database. It returns an error
// wrapping ErrNotFound when the key is absent and ErrCorrupt when the tree
// cannot be walked.
func (db *DB) Get(key string) ([]byte, error) {
	return db.findValue([]byte(key))
}

func (db *DB) findValue(keyBytes []byte) ([]byte, error) {
	if db.root == invalidPage {
		return nil, ErrNotFound
	}

	pageNum := db.root
	for depth := 0; depth < maxDepth; depth++ {
		pageData, err := db.page(pageNum)
		if err != nil {
			return nil, err
		}

		// Page header structure:
		// - mp_pgno: 4 bytes (offset 0)
		// - mp_pad: 2 bytes (offset 4)
		// - mp_flags: 2 bytes (offset 6)
		// - pb_lower: 2 bytes (offset 8)
		// - pb_upper: 2 bytes (offset 10)
		flags := binary.LittleEndian.Uint16(pageData[6:8])
		numKeys, err := nodeCount(pageData)
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", pageNum, err)
		}

		switch {
		case flags&pLeaf != 0:
			return db.searchLeafPage(pageData, numKeys, keyBytes)
		case flags&pBranch != 0:
			child, err := searchBranchPage(pageData, numKeys, keyBytes)
			if err != nil {
				return nil, fmt.Errorf("page %d: %w", pageNum, err)
			}
			pageNum = child
		default:
			return nil, fmt.Errorf("%w: page %d has unexpected type 0x%x", ErrCorrupt, pageNum, flags)
		}
	}

	return nil, fmt.Errorf("%w: tree deeper than %d levels", ErrCorrupt, maxDepth)
}

// page returns the bytes of tree page pageNum. Pages 0 and 1 are meta pages.
func (db *DB) page(pageNum uint32) ([]byte, error) {
	offset := uint64(pageNum) * pageSize
	if pageNum < 2 || offset+pageSize > uint64(len(db.data)) {
		return nil, fmt.Errorf("%w: page %d out of range", ErrCorrupt, pageNum)
	}
	pageData := db.data[offset : offset+pageSize]
	if got := binary.LittleEndian.Uint32(pageData[0:4]); got != pageNum {
		return nil, fmt.Errorf("%w: page %d header claims page %d", ErrCorrupt, pageNum, got)
	}
	return pageData, nil
}

// nodeCount derives the number of node pointers from pb_lower.
func nodeCount(pageData []byte) (int, error) {
	lower := int(binary.LittleEndian.Uint16(pageData[8:10]))
	if lower < pageHeaderSize || lower > pageSize {
		return 0, fmt.Errorf("%w: pb_lower %d out of range", ErrCorrupt, lower)
	}
	return (lower - pageHeaderSize) / 2, nil
}

// node returns node i of a page together with its key, after checking that
// the node header and key lie inside the page.
func node(pageData []byte, i int) (nodeData, key []byte, err error) {
	nodeOffset := int(binary.LittleEndian.Uint16(pageData[pageHeaderSize+i*2:]))
	if nodeOffset < pageHeaderSize || nodeOffset+nodeHeaderSize > pageSize {
		return nil, nil, fmt.Errorf("%w: node %d offset %d out of range", ErrCorrupt, i, nodeOffset)
	}
	nodeData = pageData[nodeOffset:]
	keySize := int(binary.LittleEndian.Uint16(nodeData[6:8]))
	if nodeHeaderSize+keySize > len(nodeData) {
		return nil, nil, fmt.Errorf("%w: node %d key overruns page", ErrCorrupt, i)
	}
	return nodeData, nodeData[nodeHeaderSize : nodeHeaderSize+keySize], nil
}

func (db *DB) searchLeafPage(pageData []byte, numKeys int, keyBytes []byte) ([]byte, error) {
	for i := 0; i < numKeys; i++ {
		nodeData, nodeKey, err := node(pageData, i)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(nodeKey, keyBytes) {
			continue
		}

		// MDB_node structure:
		// - mn_lo: 2 bytes (data size low)
		// - mn_hi: 2 bytes (data size high)
		// - mn_flags: 2 bytes
		// - mn_ksize: 2 bytes
		// - key: ksize bytes
		// - data: ((mn_hi << 16) | mn_lo) bytes
		dataSize := uint64(binary.LittleEndian.Uint16(nodeData[0:2])) | uint64(binary.LittleEndian.Uint16(nodeData[2:4]))<<16
		nodeFlags := binary.LittleEndian.Uint16(nodeData[4:6])
		dataStart := nodeHeaderSize + len(nodeKey)
		switch nodeFlags {
		case 0:
		case fBigData:
			if dataStart+4 > len(nodeData) {
				return nil, fmt.Errorf("%w: node %d overflow page number overruns page", ErrCorrupt, i)
			}
			return db.readOverflow(binary.LittleEndian.Uint32(nodeData[dataStart:]), dataSize)
		default:
			return nil, fmt.Errorf("%w: node flags 0x%x", ErrUnsupported, nodeFlags)
		}

		if uint64(dataStart)+dataSize > uint64(len(nodeData)) {
			return nil, fmt.Errorf("%w: node %d data overruns page", ErrCorrupt, i)
		}
		value := make([]byte, dataSize)
		copy(value, nodeData[dataStart:])
		return value, nil
	}

	return nil, ErrNotFound
}

// readOverflow returns a value stored on a run of overflow pages. The first
// page carries the header, with the run length in place of pb_lower/pb_upper,
// and the value continues contiguously across the following pages.
func (db *DB) readOverflow(pageNum uint32, dataSize uint64) ([]byte, error) {
	offset := uint64(pageNum) * pageSize
	if pageNum < 2 || offset+pageSize > uint64(len(db.data)) {
		return nil, fmt.Errorf("%w: overflow page %d out of range", ErrCorrupt, pageNum)
	}
	header := db.data[offset:]
	if got := binary.LittleEndian.Uint32(header[0:4]); got != pageNum {
		return nil, fmt.Errorf("%w: overflow page %d header claims page %d", ErrCorrupt, pageNum, got)
	}
	if flags := binary.LittleEndian.Uint16(header[6:8]); flags&pOverflow == 0 {
		return nil, fmt.Errorf("%w: page %d is not an overflow page (flags 0x%x)", ErrCorrupt, pageNum, flags)
	}
	pages := uint64(binary.LittleEndian.Uint32(header[8:12]))
	end := offset + pageHeaderSize + dataSize
	if end > offset+pages*pageSize || end > uint64(len(db.data)) {
		return nil, fmt.Errorf("%w: overflow value at page %d overruns its pages", ErrCorrupt, pageNum)
	}

	value := make([]byte, dataSize)
	copy(value, db.data[offset+pageHeaderSize:end])
	return value, nil
}

// searchBranchPage returns the child of the last node whose key is <= keyBytes.
// Node 0 has an implicit lowest key and is never compared.
func searchBranchPage(pageData []byte, numKeys int, keyBytes []byte) (uint32, error) {
	if numKeys < 1 {
		return 0, fmt.Errorf("%w: empty branch page", ErrCorrupt)
	}

	var childPage uint32
	for i := 0; i < numKeys; i++ {
		nodeData, nodeKey, err := node(pageData, i)
		if err != nil {
			return 0, err
		}
		if i > 0 && bytes.Compare(nodeKey, keyBytes) > 0 {
			break
		}
		// Branch node: pgno (4 bytes) + flags (2 bytes) + ksize (2 bytes) + key
		childPage = binary.LittleEndian.Uint32(nodeData[0:4])
	}

	return childPage, nil
}
