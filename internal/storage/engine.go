package storage

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
)

const MaxMemEntries = 5000 // Limite de entradas em RAM antes de descarregar no índice em disco

type Engine struct {
	dataDir   string
	dataPath  string
	indexPath string
	dataFile  *os.File
	indexFile *os.File
	memIndex  map[uint64]IndexEntry
}

func Open(dataDir string) (*Engine, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("erro ao criar data-dir: %w", err)
	}

	dataPath := filepath.Join(dataDir, "data.bin")
	indexPath := filepath.Join(dataDir, "index.bin")

	dataFile, err := os.OpenFile(dataPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("erro ao abrir data.bin: %w", err)
	}

	indexFile, err := os.OpenFile(indexPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		dataFile.Close()
		return nil, fmt.Errorf("erro ao abrir index.bin: %w", err)
	}

	return &Engine{
		dataDir:   dataDir,
		dataPath:  dataPath,
		indexPath: indexPath,
		dataFile:  dataFile,
		indexFile: indexFile,
		memIndex:  make(map[uint64]IndexEntry),
	}, nil
}

// Close garante que o buffer em RAM seja persistido no índice em disco antes de sair.
func (e *Engine) Close() error {
	if err := e.Flush(); err != nil {
		return err
	}
	if err := e.dataFile.Sync(); err != nil {
		return err
	}
	if err := e.indexFile.Sync(); err != nil {
		return err
	}
	err1 := e.dataFile.Close()
	err2 := e.indexFile.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

// Put insere ou atualiza uma chave com valor de tamanho variável.
func (e *Engine) Put(key uint64, value string) error {
	offset, err := e.dataFile.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}

	record := EncodeDataRecord(key, []byte(value), true)
	if _, err := e.dataFile.Write(record); err != nil {
		return err
	}

	e.memIndex[key] = IndexEntry{
		Key:    key,
		Offset: offset,
		Active: true,
	}

	if len(e.memIndex) >= MaxMemEntries {
		return e.Flush()
	}
	return nil
}

// Get busca o valor associado à chave (primeiro na RAM, depois por busca binária no disco).
func (e *Engine) Get(key uint64) (string, bool, error) {
	// 1. Verifica no buffer recente em RAM
	if entry, exists := e.memIndex[key]; exists {
		if !entry.Active {
			return "", false, nil
		}
		val, err := e.readValueAt(entry.Offset)
		return val, true, err
	}

	// 2. Busca binária direto no arquivo index.bin
	entry, found, err := e.searchDiskIndex(key)
	if err != nil || !found || !entry.Active {
		return "", false, err
	}

	val, err := e.readValueAt(entry.Offset)
	return val, true, err
}

// Delete remove logicamente a chave (tombstone).
func (e *Engine) Delete(key uint64) error {
	// Registra tombstone no data.bin para auditoria/integridade
	offset, err := e.dataFile.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	record := EncodeDataRecord(key, nil, false)
	if _, err := e.dataFile.Write(record); err != nil {
		return err
	}

	e.memIndex[key] = IndexEntry{
		Key:    key,
		Offset: offset,
		Active: false,
	}

	if len(e.memIndex) >= MaxMemEntries {
		return e.Flush()
	}
	return nil
}

// Verify valida a integridade estrutural e os checksums de data.bin e index.bin,
// a ordenação do índice e a consistência de cada entrada do índice com data.bin.
func (e *Engine) Verify() error {
	if err := e.Flush(); err != nil {
		return err
	}

	// 1. Verifica todos os registros sequencialmente em data.bin
	info, err := e.dataFile.Stat()
	if err != nil {
		return err
	}
	fileSize := info.Size()
	var pos int64 = 0

	headerBuf := make([]byte, DataHeaderLen)
	footerBuf := make([]byte, DataFooterLen)

	for pos < fileSize {
		if pos+DataHeaderLen > fileSize {
			return fmt.Errorf("cabeçalho truncado no offset %d", pos)
		}
		if _, err := e.dataFile.ReadAt(headerBuf, pos); err != nil {
			return err
		}

		magic := binary.LittleEndian.Uint32(headerBuf[0:4])
		if magic != MagicBytes {
			return fmt.Errorf("magic bytes inválidos no offset %d", pos)
		}

		valLen := int64(binary.LittleEndian.Uint32(headerBuf[13:17]))
		totalRecordLen := int64(DataHeaderLen) + valLen + int64(DataFooterLen)
		if pos+totalRecordLen > fileSize {
			return fmt.Errorf("registro truncado no offset %d", pos)
		}

		valBuf := make([]byte, valLen)
		if valLen > 0 {
			if _, err := e.dataFile.ReadAt(valBuf, pos+DataHeaderLen); err != nil {
				return err
			}
		}
		if _, err := e.dataFile.ReadAt(footerBuf, pos+DataHeaderLen+valLen); err != nil {
			return err
		}

		expectedCRC := binary.LittleEndian.Uint32(footerBuf)
		crc := crc32.NewIEEE()
		crc.Write(headerBuf)
		crc.Write(valBuf)
		if crc.Sum32() != expectedCRC {
			return fmt.Errorf("falha de checksum CRC32 no offset %d", pos)
		}

		pos += totalRecordLen
	}

	// 2. Verifica tamanho de index.bin
	idxInfo, err := e.indexFile.Stat()
	if err != nil {
		return err
	}
	if idxInfo.Size()%IndexEntryLen != 0 {
		return fmt.Errorf("index.bin corrompido: tamanho %d não é múltiplo de %d", idxInfo.Size(), IndexEntryLen)
	}
	if idxInfo.Size() == 0 && fileSize > 0 {
		return fmt.Errorf("index.bin vazio, mas data.bin possui registros")
	}

	// 3. Verifica ordenação do índice e consistência de cada entrada com data.bin
	numEntries := idxInfo.Size() / IndexEntryLen
	idxReader := bufio.NewReader(io.NewSectionReader(e.indexFile, 0, idxInfo.Size()))
	entryBuf := make([]byte, IndexEntryLen)
	var prevKey uint64

	for n := int64(0); n < numEntries; n++ {
		if _, err := io.ReadFull(idxReader, entryBuf); err != nil {
			return fmt.Errorf("falha ao ler index.bin na entrada %d: %w", n, err)
		}
		ent := DecodeIndexEntry(entryBuf)

		if n > 0 && ent.Key <= prevKey {
			return fmt.Errorf("index.bin fora de ordem ou com chave duplicada na entrada %d (chave %d)", n, ent.Key)
		}
		prevKey = ent.Key

		if ent.Offset < 0 || ent.Offset+DataHeaderLen > fileSize {
			return fmt.Errorf("index.bin: offset %d inválido para a chave %d", ent.Offset, ent.Key)
		}
		if _, err := e.dataFile.ReadAt(headerBuf, ent.Offset); err != nil {
			return fmt.Errorf("index.bin: falha ao ler data.bin no offset %d: %w", ent.Offset, err)
		}
		if binary.LittleEndian.Uint32(headerBuf[0:4]) != MagicBytes ||
			binary.LittleEndian.Uint64(headerBuf[5:13]) != ent.Key ||
			(headerBuf[4] == 1) != ent.Active {
			return fmt.Errorf("index.bin inconsistente com data.bin para a chave %d (offset %d)", ent.Key, ent.Offset)
		}
	}

	return nil
}

// searchDiskIndex executa busca binária diretamente no arquivo index.bin (O(1) RAM).
func (e *Engine) searchDiskIndex(target uint64) (IndexEntry, bool, error) {
	info, err := e.indexFile.Stat()
	if err != nil {
		return IndexEntry{}, false, err
	}
	numEntries := info.Size() / IndexEntryLen
	if numEntries == 0 {
		return IndexEntry{}, false, nil
	}

	var low, high int64 = 0, numEntries - 1
	buf := make([]byte, IndexEntryLen)

	for low <= high {
		mid := low + (high-low)/2
		if _, err := e.indexFile.ReadAt(buf, mid*IndexEntryLen); err != nil {
			return IndexEntry{}, false, err
		}
		entry := DecodeIndexEntry(buf)
		if entry.Key == target {
			return entry, true, nil
		} else if entry.Key < target {
			low = mid + 1
		} else {
			high = mid - 1
		}
	}

	return IndexEntry{}, false, nil
}

func (e *Engine) readValueAt(offset int64) (string, error) {
	header := make([]byte, DataHeaderLen)
	if _, err := e.dataFile.ReadAt(header, offset); err != nil {
		return "", err
	}
	if binary.LittleEndian.Uint32(header[0:4]) != MagicBytes {
		return "", ErrCorrupted
	}
	valLen := binary.LittleEndian.Uint32(header[13:17])
	valBuf := make([]byte, valLen)
	if valLen > 0 {
		if _, err := e.dataFile.ReadAt(valBuf, offset+DataHeaderLen); err != nil {
			return "", err
		}
	}
	return string(valBuf), nil
}

// Flush faz o merge ordenado entre memIndex (RAM) e index.bin (Disco) em streaming.
func (e *Engine) Flush() error {
	if len(e.memIndex) == 0 {
		return nil
	}

	memList := make([]IndexEntry, 0, len(e.memIndex))
	for _, entry := range e.memIndex {
		memList = append(memList, entry)
	}
	sort.Slice(memList, func(i, j int) bool {
		return memList[i].Key < memList[j].Key
	})

	tmpPath := filepath.Join(e.dataDir, "index.tmp")
	tmpFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	writer := bufio.NewWriter(tmpFile)

	if _, err := e.indexFile.Seek(0, io.SeekStart); err != nil {
		tmpFile.Close()
		return err
	}
	reader := bufio.NewReader(e.indexFile)

	diskBuf := make([]byte, IndexEntryLen)
	hasDisk := false
	var diskEntry IndexEntry

	readNextDisk := func() error {
		_, err := io.ReadFull(reader, diskBuf)
		if err == io.EOF {
			hasDisk = false
			return nil
		}
		if err != nil {
			return err
		}
		diskEntry = DecodeIndexEntry(diskBuf)
		hasDisk = true
		return nil
	}

	if err := readNextDisk(); err != nil {
		tmpFile.Close()
		return err
	}

	i := 0
	for i < len(memList) && hasDisk {
		if memList[i].Key < diskEntry.Key {
			if _, err := writer.Write(EncodeIndexEntry(memList[i])); err != nil {
				tmpFile.Close()
				return err
			}
			i++
		} else if memList[i].Key > diskEntry.Key {
			if _, err := writer.Write(EncodeIndexEntry(diskEntry)); err != nil {
				tmpFile.Close()
				return err
			}
			if err := readNextDisk(); err != nil {
				tmpFile.Close()
				return err
			}
		} else {
			// Chave atualizada ou removida: a versão mais recente (memList) vence
			if _, err := writer.Write(EncodeIndexEntry(memList[i])); err != nil {
				tmpFile.Close()
				return err
			}
			i++
			if err := readNextDisk(); err != nil {
				tmpFile.Close()
				return err
			}
		}
	}

	for i < len(memList) {
		if _, err := writer.Write(EncodeIndexEntry(memList[i])); err != nil {
			tmpFile.Close()
			return err
		}
		i++
	}

	for hasDisk {
		if _, err := writer.Write(EncodeIndexEntry(diskEntry)); err != nil {
			tmpFile.Close()
			return err
		}
		if err := readNextDisk(); err != nil {
			tmpFile.Close()
			return err
		}
	}

	if err := writer.Flush(); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		return err
	}
	tmpFile.Close()
	e.indexFile.Close()

	renameErr := os.Rename(tmpPath, e.indexPath)

	// Reabre o índice mesmo se o rename falhou, para o engine não ficar com handle fechado.
	f, err := os.OpenFile(e.indexPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return err
	}
	e.indexFile = f
	if renameErr != nil {
		return renameErr
	}

	e.memIndex = make(map[uint64]IndexEntry)
	return nil
}
