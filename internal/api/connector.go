package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"realmctl/internal/integration"
)

// An outbound connector is a client of a single registered HTTPS endpoint.
// The remote application supplies typed API arguments, not HTTP requests.
// A response is bound to one poll using an unpredictable nonce.
type connectorPoll struct {
	Version string                  `json:"version"`
	App     string                  `json:"app_id"`
	Tenant  string                  `json:"tenant"`
	Nonce   string                  `json:"nonce"`
	Reply   *integration.RelayReply `json:"reply,omitempty"`
}
type connectorRequest struct {
	ID        string          `json:"id"`
	Action    string          `json:"action"`
	Server    string          `json:"server_id,omitempty"`
	Rule      string          `json:"rule_id,omitempty"`
	Operation string          `json:"operation_id,omitempty"`
	Match     string          `json:"if_match,omitempty"`
	Preview   string          `json:"preview_id,omitempty"`
	Body      json.RawMessage `json:"body,omitempty"`
	Expires   time.Time       `json:"expires_at"`
}

func (q connectorRequest) route() (string, string, bool) {
	switch q.Action {
	case "capabilities", "servers", "alerts":
		return "GET", "/" + q.Action, true
	case "operation":
		if integration.ObjectID.MatchString(q.Operation) {
			return "GET", "/operations/" + q.Operation, true
		}
	}
	if !integration.ServerID.MatchString(q.Server) {
		return "", "", false
	}
	base := "/servers/" + q.Server
	switch q.Action {
	case "metrics", "rules":
		return "GET", base + "/" + q.Action, true
	case "create":
		return "POST", base + "/rules", true
	case "preview":
		return "POST", base + "/changes/preview", true
	case "commit":
		return "POST", base + "/changes", true
	}
	if !integration.RuleID.MatchString(q.Rule) {
		return "", "", false
	}
	path := base + "/rules/" + q.Rule
	switch q.Action {
	case "rule":
		return "GET", path, true
	case "update":
		return "PUT", path, true
	case "delete":
		return "DELETE", path, true
	case "toggle":
		return "PATCH", path, true
	}
	return "", "", false
}

type replyBuffer struct {
	headers http.Header
	bytes.Buffer
	status int
}

func (b *replyBuffer) Header() http.Header { return b.headers }
func (b *replyBuffer) WriteHeader(n int)   { b.status = n }
func (s *Server) connectorValid(app integration.Entry) bool {
	current, ok := s.apps.Read().Apps[app.ID]
	return ok && current.Kind == "connector" && current.Generation == app.Generation && time.Now().Before(current.Expires)
}
func (s *Server) runConnectorRequest(ctx context.Context, app integration.Entry, q connectorRequest) *integration.RelayReply {
	method, path, ok := q.route()
	if !ok || !q.Expires.After(time.Now()) || q.Expires.After(time.Now().Add(2*time.Minute)) || !requestKey.MatchString(q.ID) || method == "GET" && len(q.Body) > 0 {
		return &integration.RelayReply{ID: q.ID, Status: 400, Body: json.RawMessage(`{"code":"invalid_connector_request"}`)}
	}
	req, err := http.NewRequestWithContext(ctx, method, v1Root+path, bytes.NewReader(q.Body))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	if q.Match != "" {
		req.Header.Set("If-Match", q.Match)
	}
	if q.Preview != "" {
		req.Header.Set("X-Preview-ID", q.Preview)
	}
	if method != "GET" {
		req.Header.Set("Idempotency-Key", q.ID)
	}
	buf := &replyBuffer{headers: http.Header{}}
	p := integration.Principal{Entry: app, Scopes: app.Scopes(), Source: "connector"}
	s.dispatch(buf, req, p, func() bool { return s.connectorValid(app) && time.Now().Before(q.Expires) })
	data := buf.Bytes()
	if len(data) > 2<<20 || !json.Valid(data) {
		buf.status = 502
		data = []byte(`{"code":"invalid_connector_response"}`)
	}
	return &integration.RelayReply{ID: q.ID, Status: buf.status, ETag: buf.Header().Get("ETag"), Body: data, RequestID: buf.Header().Get("X-Request-ID")}
}

var errReceiver = errors.New("receiver_unavailable")
var errResponse = errors.New("invalid_response")

func (s *Server) pollConnector(ctx context.Context, a integration.Entry, reply *integration.RelayReply) (*integration.RelayReply, error) {
	if !s.connectorValid(a) {
		return nil, integration.ErrGrant
	}
	poll := connectorPoll{Version: "v1", App: a.ID, Tenant: a.Tenant, Nonce: integration.Random(16), Reply: reply}
	payload, err := json.Marshal(poll)
	if err != nil {
		return nil, errResponse
	}
	req, err := signedRequest(ctx, a.Relay, a.RelaySecret, poll.Nonce, payload)
	if err != nil {
		return reply, errReceiver
	}
	resp, err := s.portal.client.Do(req)
	if err != nil {
		return reply, errReceiver
	}
	defer resp.Body.Close()
	if resp.StatusCode == 204 {
		return nil, nil
	}
	if resp.StatusCode != 200 {
		return reply, errReceiver
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (256<<10)+4097))
	if err != nil || len(raw) > (256<<10)+4096 || !integration.Equal(integration.Signature(a.RelaySecret, "reply."+poll.Nonce+".", raw), resp.Header.Get("X-Realmctl-Signature")) {
		return reply, errResponse
	}
	var job connectorRequest
	if strictJSON(raw, &job) != nil || !requestKey.MatchString(job.ID) {
		return reply, errResponse
	}
	if !s.connectorValid(a) {
		return nil, integration.ErrGrant
	}
	return s.runConnectorRequest(ctx, a, job), nil
}
func (s *Server) connectorLoop(ctx context.Context) {
	type worker struct {
		gen    string
		cancel context.CancelFunc
	}
	workers := map[string]worker{}
	var wg sync.WaitGroup
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		state := s.apps.Read()
		for id, w := range workers {
			a, ok := state.Apps[id]
			if !ok || w.gen != a.Generation || !time.Now().Before(a.Expires) {
				w.cancel()
				delete(workers, id)
				s.portal.invalidate(id)
			}
		}
		for _, app := range state.Apps {
			if app.Kind != "connector" || !time.Now().Before(app.Expires) {
				continue
			}
			if _, ok := workers[app.ID]; ok {
				continue
			}
			scope, cancel := context.WithCancel(ctx)
			workers[app.ID] = worker{gen: app.Generation, cancel: cancel}
			wg.Add(1)
			go func(sc context.Context, a integration.Entry) { defer wg.Done(); s.runConnector(sc, a) }(scope, app)
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	for _, w := range workers {
		w.cancel()
	}
	wg.Wait()
}
func (s *Server) runConnector(ctx context.Context, a integration.Entry) {
	var reply *integration.RelayReply
	delay := time.Second
	for ctx.Err() == nil && s.connectorValid(a) {
		next, err := s.pollConnector(ctx, a, reply)
		if ctx.Err() != nil || !s.connectorValid(a) {
			return
		}
		reply = next
		status := connectorState{At: time.Now().UTC().Format(time.RFC3339), Connected: err == nil}
		if err != nil {
			status.Problem = err.Error()
			delay = min(delay*2, 60*time.Second)
		} else if reply != nil {
			delay = 100 * time.Millisecond
		} else {
			delay = 2 * time.Second
		}
		s.portal.mu.Lock()
		s.portal.connectors[a.ID] = status
		s.portal.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
