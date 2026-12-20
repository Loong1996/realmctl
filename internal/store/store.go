package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"realmctl/internal/model"
)

var ErrUnwritable = fmt.Errorf("配置无法安全写入")

type Store struct {
	dir  string
	path string
	mu   chan struct{}
	st   model.State
}

func Open(dir string) (*Store, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, err
	}
	s := &Store{
		dir:  abs,
		path: filepath.Join(abs, "state.json"),
		mu:   make(chan struct{}, 1),
	}
	s.mu <- struct{}{}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.st = model.NewState()
		if err := s.persist(s.st); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err := json.Unmarshal(raw, &s.st); err != nil {
		return nil, fmt.Errorf("读取 %s：%w", s.path, err)
	}
	model.Normalize(&s.st)
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Path() string { return s.path }

func (s *Store) lock()   { <-s.mu }
func (s *Store) unlock() { s.mu <- struct{}{} }

func (s *Store) Snapshot() model.State {
	s.lock()
	defer s.unlock()
	return model.Clone(s.st)
}

func (s *Store) Update(fn func(*model.State) error) error {
	s.lock()
	defer s.unlock()
	next := model.Clone(s.st)
	if err := fn(&next); err != nil {
		return err
	}
	model.Normalize(&next)
	added, expired, err := s.archive(&next)
	if err != nil {
		return fmt.Errorf("%w，保存变更历史失败，未修改配置：%w", ErrUnwritable, err)
	}
	next.Change = model.Change{}
	if err := s.persist(next); err != nil {
		if added != "" {
			_ = os.Remove(added)
		}
		return fmt.Errorf("%w：%w", ErrUnwritable, err)
	}
	s.st = next
	for _, file := range expired {
		_ = os.Remove(file)
	}
	return nil
}

func (s *Store) persist(st model.State) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return WritePrivate(s.path, raw)
}

// WritePrivate publishes an entire file, never a partially written secret or
// configuration. Sync the contents before renaming so a durable application
// receipt cannot race ahead of the corresponding configuration write.
func WritePrivate(path string, data []byte) error {
	parent := filepath.Dir(path)
	f, err := os.CreateTemp(parent, "."+filepath.Base(path)+"-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Some file systems cannot sync directory descriptors. After rename the
	// visible file is authoritative even on such systems.
	if dir, e := os.Open(parent); e == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

// ConfigureListener atomically validates a new runtime-only reservation
// against current rules while the caller commits its separate config file.
// There is no need to rewrite state.json or advance rule history.
func (s *Store) ConfigureListener(port int, publish func(model.State) error) error {
	s.lock()
	defer s.unlock()
	if err := publish(model.Clone(s.st)); err != nil {
		return err
	}
	s.st.IntegrationPort = port
	return nil
}
