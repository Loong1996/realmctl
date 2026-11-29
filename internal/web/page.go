package web

import (
	"bytes"
	"encoding/json"
)

func IndexHTML(version string) ([]byte, error) {
	body, err := File("index.html")
	if err != nil {
		return nil, err
	}
	quoted, err := json.Marshal(version)
	if err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(body, []byte(`"__REALMCTL_VERSION__"`), quoted), nil
}
