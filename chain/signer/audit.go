package signer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

const (
	auditBytes = 64 << 20
	auditFiles = 5
)

// Audit writes every request to a file, one JSON object in a line, and keeps the last few files.
type Audit struct {
	mu   sync.Mutex
	path string
	file *os.File
	size int64
	max  int64
}

// OpenAudit appends to the file at path.
func OpenAudit(path string) (*Audit, error) {
	a := &Audit{path: path, max: auditBytes}
	return a, a.open()
}

func (a *Audit) open() error {
	f, err := os.OpenFile(a.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	a.file, a.size = f, info.Size()
	return nil
}

// Write appends a record. It does not wait for the disk: the signing state does, and that is what prevents double signing.
func (a *Audit) Write(r Record) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.size > a.max {
		if err := a.rotate(); err != nil {
			return fmt.Errorf("audit log: %w", err)
		}
	}
	n, err := a.file.Write(append(line, '\n'))
	a.size += int64(n)
	if err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	return nil
}

func (a *Audit) rotate() error {
	if err := a.file.Close(); err != nil {
		return err
	}
	for i := auditFiles - 1; i > 0; i-- {
		old := a.path
		if i > 1 {
			old = fmt.Sprintf("%s.%d", a.path, i-1)
		}
		if err := os.Rename(old, fmt.Sprintf("%s.%d", a.path, i)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return a.open()
}

// Close ends the log.
func (a *Audit) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return errors.Join(a.file.Sync(), a.file.Close())
}
