package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"realmctl/internal/model"
)

func TestLostNoticeDoesNotLoseOrReplayWrite(t *testing.T) {
	m := testManager(t, true)
	const id = "authenticated-test-peer"
	if err := m.store.Update(func(s *model.State) error {
		s.Servers = append(s.Servers, model.LinkedServer{ID: id, Reverse: true})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	finish := make(chan int, 1)
	go func() {
		code, _, _ := m.reverseCall(ctx, id, "PATCH", "/api/rules/one", bytes.NewBufferString(`{"enabled":true}`), "")
		finish <- code
	}()
	poll := func() envelope {
		response := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/reverse/next", bytes.NewBufferString("{}")).WithContext(ctx)
		m.nextReverse(response, req, id)
		var msg envelope
		if err := json.Unmarshal(response.Body.Bytes(), &msg); err != nil || msg.ID == "" || msg.Method != "" || len(msg.Body) > 0 {
			t.Fatal("notification leaked operation or failed", err, msg)
		}
		return msg
	}
	lost := poll()
	next := poll()
	if next.ID != lost.ID {
		t.Fatal("request lost on disconnect")
	}
	post := func(offer envelope, server string, want int) envelope {
		raw, _ := json.Marshal(offer)
		res := httptest.NewRecorder()
		m.claimReverse(res, httptest.NewRequest("POST", "/reverse/claim", bytes.NewReader(raw)), server)
		if res.Code != want {
			t.Fatalf("got %d want %d", res.Code, want)
		}
		var cmd envelope
		if err := json.Unmarshal(res.Body.Bytes(), &cmd); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	post(next, "other", 403)
	cmd := post(next, id, 200)
	if cmd.Method != "PATCH" || cmd.Path != "/api/rules/one" || string(cmd.Body) != `{"enabled":true}` {
		t.Fatal(cmd)
	}
	post(lost, id, 409)
	m.mu.Lock()
	m.pending[next.ID].result <- envelope{Code: 200, Body: json.RawMessage("{}")}
	m.mu.Unlock()
	if <-finish != 200 {
		t.Fatal("missing response")
	}
	post(next, id, 404)
}
