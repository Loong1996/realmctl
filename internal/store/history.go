package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"time"

	"realmctl/internal/model"
)

const limitHistory = 50

var snapshotName = regexp.MustCompile(`^[a-f0-9]{36}$`)

func pathOf(dir, id string) string { return filepath.Join(dir, "history", id+".json") }

// A snapshot is published before the state that indexes it. A failed write
// keeps the previous configuration and never exposes a half-written version.
func (s *Store) archive(next *model.State) (added, expired string, err error) {
	previous, current := model.Export(s.st), model.Export(*next)
	if reflect.DeepEqual(previous, current) {
		return "", "", nil
	}
	changes := model.Compare(previous, current)
	if len(changes) == 0 {
		return "", "", nil
	}
	info := next.Change
	if info.By == "" {
		info.By = "本机"
	}
	if info.Action == "" {
		info.Action = "修改配置"
	}
	rec := model.VersionRecord{Change: info, ID: model.NewToken(), At: model.Stamp(time.Now()), Summary: model.Summary(changes), Count: len(changes)}
	item := model.Archive{VersionRecord: rec, Changes: changes, Document: previous}
	raw, err := json.Marshal(item)
	if err != nil {
		return "", "", err
	}
	name := pathOf(s.dir, rec.ID)
	if err = os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return "", "", err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", "", err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(name)
		return "", "", err
	}
	next.History = append(next.History, rec)
	if n := len(next.History); n > limitHistory {
		id := next.History[n-limitHistory-1].ID
		if snapshotName.MatchString(id) {
			expired = pathOf(s.dir, id)
		}
		next.History = next.History[n-limitHistory:]
	}
	model.AddEvent(next, "info", info.By+" · "+info.Action+" · "+rec.Summary)
	return name, expired, nil
}

func ReadArchive(dir string, st model.State, id string) (model.Archive, error) {
	var a model.Archive
	if snapshotName.MatchString(id) {
		for _, r := range st.History {
			if r.ID != id {
				continue
			}
			raw, err := os.ReadFile(pathOf(dir, id))
			if err == nil && json.Unmarshal(raw, &a) == nil && a.ID == id && a.Document.Format == model.ConfigFormat {
				return a, nil
			}
			return model.Archive{}, errors.New("记录文件缺失或损坏，未恢复任何配置")
		}
	}
	return a, errors.New("该版本不存在或已过保留期")
}
