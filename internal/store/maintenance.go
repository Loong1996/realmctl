package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

// A crash between archive creation, state publication and rotation can leave
// an unreferenced snapshot. Require its actual archive envelope and ID as
// well as its filename, permissions, age and lack of references.
func staleSnapshot(path string, info os.FileInfo, keep map[string]bool) bool {
	id, ok := strings.CutSuffix(info.Name(), ".json")
	if !ok || !snapshotName.MatchString(id) || keep[id] || info.Size() > storage.HistoryMaxBytes {
		return false
	}
	var doc struct {
		ID       string `json:"id"`
		Document struct {
			Format string `json:"format"`
		} `json:"document"`
	}
	data, e := os.ReadFile(path)
	return e == nil && json.Unmarshal(data, &doc) == nil && doc.ID == id && doc.Document.Format == model.ConfigFormat
}

func (s *Store) Reclaim(now time.Time) (int64, error) {
	s.lock()
	defer s.unlock()
	keep := make(map[string]bool, len(s.st.History))
	for _, v := range s.st.History {
		keep[v.ID] = true
	}
	var freed int64
	var problem error
	removed := 0
	for _, folder := range []string{"", "workflows", "history", "api-tls"} {
		root := filepath.Join(s.dir, folder)
		info, err := os.Lstat(root)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			problem = ErrUnwritable
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			problem = ErrUnwritable
			continue
		}
		for _, e := range entries {
			if removed >= 128 {
				return freed, problem
			}
			if folder != "history" && !storage.StagingFile(folder, e.Name()) {
				continue
			}
			fi, err := e.Info()
			if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || now.Sub(fi.ModTime()) < 24*time.Hour {
				continue
			}
			path := filepath.Join(root, e.Name())
			if folder == "history" && !staleSnapshot(path, fi, keep) {
				continue
			}
			if err = os.Remove(path); err == nil {
				freed += fi.Size()
				removed++
			} else if !os.IsNotExist(err) {
				problem = ErrUnwritable
			}
		}
	}
	return freed, problem
}
