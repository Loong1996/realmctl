package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"realmctl/internal/engine"
	"realmctl/internal/ops"
)

func readTargetBody(w http.ResponseWriter, r *http.Request, dest any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("预期单个配置对象")
	}
	return nil
}

func (s *Server) changeTarget(w http.ResponseWriter, r *http.Request) {
	change := ops.TargetChange{Host: r.PathValue("host")}
	if r.Method != http.MethodPost {
		tag := r.Header.Get("If-Match")
		if len(tag) < 3 || tag[0] != '"' || tag[len(tag)-1] != '"' {
			writeErr(w, http.StatusPreconditionRequired, "缺少配置版本，请刷新后重试。")
			return
		}
		change.Revision = tag[1 : len(tag)-1]
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		change.Save = &ops.TargetIn{}
		if err := readTargetBody(w, r, change.Save); err != nil {
			writeErr(w, http.StatusBadRequest, "机器配置格式不正确或超过 1 MiB")
			return
		}
	case http.MethodPatch:
		var in struct {
			Enabled *bool `json:"enabled"`
		}
		if err := readTargetBody(w, r, &in); err != nil || in.Enabled == nil {
			writeErr(w, http.StatusBadRequest, "请指定启用或停用")
			return
		}
		change.Enabled = in.Enabled
	case http.MethodDelete:
		change.Delete = true
	}
	target, sync, err := s.Engine.ChangeTarget(change, attribution(r, "编辑端口组"))
	if errors.Is(err, ops.ErrStaleTarget) {
		writeErr(w, http.StatusPreconditionFailed, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ops.TargetResult
		engine.Result
	}{target, sync})
}
