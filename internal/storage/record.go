package storage

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
)

const (
	MagicBytes    uint32 = 0x53454E47 // "SENG"
	DataHeaderLen        = 4 + 1 + 8 + 4
	DataFooterLen        = 4
	IndexEntryLen        = 8 + 8 + 1 // 17 bytes fixos
)

var (
	ErrCorrupted = errors.New("registro corrompido ou magic/crc invalido")
)

type IndexEntry struct {
	Key    uint64
	Offset int64
	Active bool
}

// EncodeIndexEntry serializa uma entrada de índice em exatos 17 bytes.
func EncodeIndexEntry(e IndexEntry) []byte {
	buf := make([]byte, IndexEntryLen)
	binary.LittleEndian.PutUint64(buf[0:8], e.Key)
	binary.LittleEndian.PutUint64(buf[8:16], uint64(e.Offset))
	if e.Active {
		buf[16] = 1
	} else {
		buf[16] = 0
	}
	return buf
}

// DecodeIndexEntry lê 17 bytes e reconstrói a IndexEntry.
func DecodeIndexEntry(buf []byte) IndexEntry {
	return IndexEntry{
		Key:    binary.LittleEndian.Uint64(buf[0:8]),
		Offset: int64(binary.LittleEndian.Uint64(buf[8:16])),
		Active: buf[16] == 1,
	}
}

// EncodeDataRecord monta o pacote binário para gravação no data.bin.
func EncodeDataRecord(key uint64, value []byte, active bool) []byte {
	valLen := uint32(len(value))
	totalLen := DataHeaderLen + int(valLen) + DataFooterLen
	buf := make([]byte, totalLen)

	binary.LittleEndian.PutUint32(buf[0:4], MagicBytes)
	if active {
		buf[4] = 1
	} else {
		buf[4] = 0
	}
	binary.LittleEndian.PutUint64(buf[5:13], key)
	binary.LittleEndian.PutUint32(buf[13:17], valLen)
	copy(buf[17:17+valLen], value)

	checksum := crc32.ChecksumIEEE(buf[0 : 17+valLen])
	binary.LittleEndian.PutUint32(buf[17+valLen:], checksum)

	return buf
}
