package control

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

func TestDatabaseStorageLocation(t *testing.T) {
	selectFixtureStore(t)
	s, _ := fixture(t)
	admin := testConsole(t, s).login(t)
	raw, _ := admin.call(t, "GET /database/health", "", 200)
	var info struct {
		Driver string `json:"driver"`
		Dir    string `json:"data_dir"`
		Path   string `json:"db_path"`
		Volume string `json:"db_volume"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	if info.Driver != "sqlite" || !filepath.IsAbs(info.Dir) || info.Path != filepath.Join(s.options.DataDir, "controller.db") || info.Volume != "" {
		t.Fatalf("wrong SQLite location: %+v", info)
	}

	// Storage hints are determined by the active binding, even if the
	// provisioning service is temporarily unavailable.
	for _, tc := range []struct{ driver, name, volume, path string }{
		{"mysql", "web:hopaxis_managed.mysql", "hopaxis-panel-mysql", "/var/lib/mysql"},
		{"postgres", "web:hopaxis_managed.postgres", "hopaxis-panel-postgres", "/var/lib/postgresql/data"},
		{"mysql", "web:east.mysql", "", ""},
		{"postgres", "west.postgres.dsn", "", ""},
		{"mysql", "", "", ""},
	} {
		result := map[string]any{}
		s.storageInfo(result, persist.PrimaryProfile{Driver: tc.driver, Name: tc.name})
		volume, _ := result["db_volume"].(string)
		path, _ := result["db_path"].(string)
		if path != tc.path || volume != tc.volume || result["data_dir"] != info.Dir {
			t.Errorf("wrong storage for %q: %v", tc.name, result)
		}
	}
}
