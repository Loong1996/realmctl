package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"realmctl/internal/model"
)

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
		return fmt.Errorf("保存变更历史失败，未修改配置：%w", err)
	}
	next.Change = model.Change{}
	if err := s.persist(next); err != nil {
		if added != "" {
			_ = os.Remove(added)
		}
		return err
	}
	s.st = next
	if expired != "" {
		_ = os.Remove(expired)
	}
	return nil
}

func (s *Store) persist(st model.State) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
