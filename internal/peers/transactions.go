package peers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"

	"realmctl/internal/model"
)

// These two methods are available only on the paired transport. They are not
// forwarded by the general panel proxy, even for a local administrator.
var receiptPath = regexp.MustCompile(`^/api/app-receipts/[a-f0-9]{32}$`)

func wireOperation(method, path string) bool {
	return allowedOperation(method, path) || method == http.MethodPost && path == "/api/apply-rules" || method == http.MethodGet && receiptPath.MatchString(path)
}
func (m *Manager) ApplyRules(ctx context.Context, peer model.LinkedServer, payload []byte, version string) (int, []byte, error) {
	if len(payload) > 1<<20 || len(version) != 64 {
		return 0, nil, errors.New("invalid transaction")
	}
	return m.call(ctx, peer, http.MethodPost, "/api/apply-rules", bytes.NewReader(payload), `"`+version+`"`)
}
func (m *Manager) RuleReceipt(ctx context.Context, peer model.LinkedServer, id string) (int, []byte, error) {
	path := "/api/app-receipts/" + id
	if !receiptPath.MatchString(path) {
		return 0, nil, errors.New("invalid receipt")
	}
	return m.call(ctx, peer, http.MethodGet, path, nil, "")
}
