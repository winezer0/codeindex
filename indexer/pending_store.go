package indexer

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultPendingMemoryLimit = 8 << 20
	defaultPendingBatchSize   = 512
	maxPendingRecordSize      = 16 << 20
	maxPendingSpillBytes      = 256 << 20
)

var errPendingStoreClosed = errors.New("pending dataflow store is closed")

type pendingDataflowStore struct {
	mu          sync.Mutex
	memoryLimit int
	spillLimit  int64
	memory      []basetypes.DataflowFact
	memoryBytes int
	file        *os.File
	filePath    string
	fileBytes   int64
	count       int
	closed      bool
}

var _ resolverpipeline.PendingDataflowStore = (*pendingDataflowStore)(nil)

func newPendingDataflowStore() *pendingDataflowStore {
	return newPendingDataflowStoreWithLimit(defaultPendingMemoryLimit)
}

// newPendingDataflowStoreWithLimit creates a store with a bounded memory budget.
func newPendingDataflowStoreWithLimit(limit int) *pendingDataflowStore {
	return newPendingDataflowStoreWithLimits(limit, maxPendingSpillBytes)
}

func newPendingDataflowStoreWithLimits(limit int, spillLimit int64) *pendingDataflowStore {
	if limit <= 0 {
		limit = defaultPendingMemoryLimit
	}
	if spillLimit <= 0 {
		spillLimit = maxPendingSpillBytes
	}
	return &pendingDataflowStore{memoryLimit: limit, spillLimit: spillLimit}
}

// Append adds facts and spills buffered data to a temporary file after the memory budget is exceeded.
func (s *pendingDataflowStore) Append(ctx context.Context, facts []basetypes.DataflowFact) error {
	if s == nil || len(facts) == 0 {
		return nil
	}
	if err := contextError(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errPendingStoreClosed
	}
	for _, fact := range facts {
		encoded, err := json.Marshal(fact)
		if err != nil {
			return fmt.Errorf("encode pending dataflow fact: %w", err)
		}
		if len(encoded) > maxPendingRecordSize {
			return fmt.Errorf("pending dataflow fact exceeds %d bytes", maxPendingRecordSize)
		}
		if s.file == nil && s.memoryBytes+len(encoded) <= s.memoryLimit {
			s.memory = append(s.memory, basetypes.CloneDataflowFact(fact))
			s.memoryBytes += len(encoded)
			s.count++
			continue
		}
		if s.file == nil {
			if err := s.spillLocked(); err != nil {
				return err
			}
		}
		if s.fileBytes+int64(4+len(encoded)) > s.spillLimit {
			return fmt.Errorf("pending dataflow spill exceeds %d bytes", s.spillLimit)
		}
		if err := writePendingRecord(s.file, encoded); err != nil {
			return fmt.Errorf("write pending dataflow fact: %w", err)
		}
		s.fileBytes += int64(4 + len(encoded))
		s.count++
	}
	return nil
}

// Process retries all current facts in bounded batches and retains only unresolved facts.
func (s *pendingDataflowStore) Process(ctx context.Context, batchSize int, process resolverpipeline.PendingDataflowProcessor) (int, error) {
	if s == nil || process == nil {
		return 0, nil
	}
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	if batchSize <= 0 {
		batchSize = defaultPendingBatchSize
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, errPendingStoreClosed
	}
	sourceMemory, sourceFile, sourcePath, sourceCount := s.detachLocked()
	s.mu.Unlock()
	if sourceCount == 0 {
		return 0, nil
	}

	s.mu.Lock()
	memoryLimit := s.memoryLimit
	spillLimit := s.spillLimit
	s.mu.Unlock()
	next := newPendingDataflowStoreWithLimits(memoryLimit, spillLimit)
	resolved := 0
	processBatch := func(batch []basetypes.DataflowFact) error {
		remaining, count, err := process(batch)
		if err != nil {
			return err
		}
		resolved += count
		return next.Append(ctx, remaining)
	}
	var err error
	if sourceFile != nil {
		err = processPendingFile(ctx, sourcePath, batchSize, processBatch)
	} else {
		err = processPendingMemory(ctx, sourceMemory, batchSize, processBatch)
	}
	if err != nil {
		_ = next.Close()
		s.restore(sourceMemory, sourceFile, sourcePath, sourceCount)
		return resolved, err
	}
	if sourceFile != nil {
		if err := sourceFile.Close(); err != nil {
			_ = next.Close()
			s.restore(sourceMemory, sourceFile, sourcePath, sourceCount)
			return resolved, err
		}
		if err := os.Remove(sourcePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			// The source is closed and no longer readable by the store. Keep the
			// processed result so a cleanup failure cannot lose pending facts.
			s.adopt(next)
			return resolved, err
		}
	}
	s.adopt(next)
	return resolved, nil
}

// HasPending reports whether facts remain queued for resolver processing.
func (s *pendingDataflowStore) HasPending() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count > 0
}

// Reset releases all pending facts and removes the temporary spill file.
func (s *pendingDataflowStore) Reset() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.memory = nil
	s.memoryBytes = 0
	s.count = 0
	return s.closeFileLocked()
}

// Close releases the store and prevents further appends.
func (s *pendingDataflowStore) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.memory = nil
	s.memoryBytes = 0
	s.count = 0
	return s.closeFileLocked()
}

// spillLocked moves in-memory facts into a framed temporary file.
func (s *pendingDataflowStore) spillLocked() error {
	file, err := os.CreateTemp("", "codeindex-pending-*.bin")
	if err != nil {
		return fmt.Errorf("create pending dataflow spill: %w", err)
	}
	var fileBytes int64
	for _, fact := range s.memory {
		encoded, encodeErr := json.Marshal(fact)
		if encodeErr != nil {
			_ = file.Close()
			_ = os.Remove(file.Name())
			return fmt.Errorf("encode pending dataflow spill: %w", encodeErr)
		}
		if fileBytes+int64(4+len(encoded)) > s.spillLimit {
			_ = file.Close()
			_ = os.Remove(file.Name())
			return fmt.Errorf("pending dataflow spill exceeds %d bytes", s.spillLimit)
		}
		if writeErr := writePendingRecord(file, encoded); writeErr != nil {
			_ = file.Close()
			_ = os.Remove(file.Name())
			return fmt.Errorf("write pending dataflow spill: %w", writeErr)
		}
		fileBytes += int64(4 + len(encoded))
	}
	s.file, s.filePath, s.fileBytes, s.memory = file, file.Name(), fileBytes, nil
	s.memoryBytes = 0
	return nil
}

// detachLocked removes the current source so it can be processed independently.
func (s *pendingDataflowStore) detachLocked() ([]basetypes.DataflowFact, *os.File, string, int) {
	memory, file, path, count := s.memory, s.file, s.filePath, s.count
	s.memory, s.file, s.filePath, s.fileBytes, s.memoryBytes, s.count = nil, nil, "", 0, 0, 0
	return memory, file, path, count
}

// restore puts an unprocessed source back into the store after a failed retry.
func (s *pendingDataflowStore) restore(memory []basetypes.DataflowFact, file *os.File, path string, count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.memory, s.file, s.filePath, s.count = memory, file, path, count
	if file != nil {
		if info, err := file.Stat(); err == nil {
			s.fileBytes = info.Size()
		}
	}
	if file != nil {
		_, _ = file.Seek(0, io.SeekEnd)
	}
}

// adopt replaces the store contents with the successful retry result.
func (s *pendingDataflowStore) adopt(next *pendingDataflowStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next.mu.Lock()
	defer next.mu.Unlock()
	s.memory, s.memoryBytes, s.file, s.filePath, s.fileBytes, s.count = next.memory, next.memoryBytes, next.file, next.filePath, next.fileBytes, next.count
	next.memory, next.file, next.filePath, next.fileBytes, next.memoryBytes, next.count = nil, nil, "", 0, 0, 0
}

// closeFileLocked closes and removes the active spill file.
func (s *pendingDataflowStore) closeFileLocked() error {
	var closeErr error
	if s.file != nil {
		closeErr = s.file.Close()
	}
	if s.filePath != "" {
		if err := os.Remove(s.filePath); closeErr == nil && !errors.Is(err, os.ErrNotExist) {
			closeErr = err
		}
	}
	s.file, s.filePath, s.fileBytes = nil, "", 0
	return closeErr
}

// processPendingMemory processes an in-memory source in bounded batches.
func processPendingMemory(ctx context.Context, source []basetypes.DataflowFact, batchSize int, process func([]basetypes.DataflowFact) error) error {
	for offset := 0; offset < len(source); offset += batchSize {
		if err := contextError(ctx); err != nil {
			return err
		}
		end := offset + batchSize
		if end > len(source) {
			end = len(source)
		}
		batch := cloneDataflowFacts(source[offset:end])
		if err := process(batch); err != nil {
			return err
		}
	}
	return nil
}

// processPendingFile streams a framed spill file in bounded batches.
func processPendingFile(ctx context.Context, path string, batchSize int, process func([]basetypes.DataflowFact) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	batch := make([]basetypes.DataflowFact, 0, batchSize)
	for {
		if err := contextError(ctx); err != nil {
			return err
		}
		fact, err := readPendingRecord(file)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read pending dataflow spill: %w", err)
		}
		batch = append(batch, fact)
		if len(batch) == batchSize {
			if err := process(batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		return process(batch)
	}
	return nil
}

// writePendingRecord writes one length-prefixed fact record.
func writePendingRecord(file *os.File, encoded []byte) error {
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(encoded)))
	if err := writePendingBytes(file, header[:]); err != nil {
		return err
	}
	return writePendingBytes(file, encoded)
}

// writePendingBytes completes short writes from the operating system.
func writePendingBytes(file *os.File, data []byte) error {
	for len(data) > 0 {
		written, err := file.Write(data)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		data = data[written:]
	}
	return nil
}

// readPendingRecord reads one length-prefixed fact record.
func readPendingRecord(file *os.File) (basetypes.DataflowFact, error) {
	var header [4]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return basetypes.DataflowFact{}, err
	}
	length := binary.LittleEndian.Uint32(header[:])
	if length == 0 || length > maxPendingRecordSize {
		return basetypes.DataflowFact{}, fmt.Errorf("invalid pending dataflow record size %d", length)
	}
	encoded := make([]byte, length)
	if _, err := io.ReadFull(file, encoded); err != nil {
		return basetypes.DataflowFact{}, err
	}
	var fact basetypes.DataflowFact
	if err := json.Unmarshal(encoded, &fact); err != nil {
		return basetypes.DataflowFact{}, err
	}
	return fact, nil
}

// cloneDataflowFacts prevents processors from mutating store-owned facts.
func cloneDataflowFacts(facts []basetypes.DataflowFact) []basetypes.DataflowFact {
	clones := make([]basetypes.DataflowFact, len(facts))
	for index, fact := range facts {
		clones[index] = basetypes.CloneDataflowFact(fact)
	}
	return clones
}

// contextError normalizes nil and canceled contexts for store operations.
func contextError(ctx context.Context) error {
	if ctx == nil {
		return context.Canceled
	}
	return ctx.Err()
}
