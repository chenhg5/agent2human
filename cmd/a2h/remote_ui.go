package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/chenhg5/agent2human/internal/adapter/remote"
	"github.com/chenhg5/agent2human/internal/port"
)

const maxRulesBody = 64 << 10

func serveRemoteRules(handler http.Handler) func(context.Context, port.WorkbenchRequest) port.WorkbenchResponse {
	return func(ctx context.Context, in port.WorkbenchRequest) port.WorkbenchResponse {
		if len(in.Body) > maxRulesBody || !strings.HasPrefix(in.URI, "/api/") || in.Method == "" {
			return port.WorkbenchResponse{Status: http.StatusBadRequest, Body: []byte(`{"error":"invalid_request","message":"Invalid remote rules request."}`)}
		}
		req, err := http.NewRequestWithContext(ctx, in.Method, in.URI, bytes.NewReader(in.Body))
		if err != nil || req.URL.Host != "" || req.URL.Fragment != "" {
			return port.WorkbenchResponse{Status: http.StatusBadRequest, Body: []byte(`{"error":"invalid_request","message":"Invalid remote rules request."}`)}
		}
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return port.WorkbenchResponse{Status: out.Code, Body: out.Body.Bytes()}
	}
}

func forwardRemoteRules(transport *remote.Manager, hub port.RemoteStatus) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRulesBody))
		if err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_request", "message": "The rule request is too large."})
			return
		}
		if len(body) > 0 {
			if contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); contentType != "application/json" {
				w.WriteHeader(http.StatusUnsupportedMediaType)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_content_type", "message": "Expected a JSON request."})
				return
			}
		}
		result, err := transport.RulesRequest(r.Context(), hub, port.WorkbenchRequest{Method: r.Method, URI: r.URL.RequestURI(), Body: body})
		if err != nil || result.Status < 200 || result.Status > 599 || (len(result.Body) > 0 && !json.Valid(result.Body)) {
			w.WriteHeader(http.StatusBadGateway)
			msg := "The remote rules request failed."
			if err != nil {
				msg = err.Error()
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "remote_workbench_failed", "message": msg, "suggestion": "Check a2h remote status, then reopen the workbench."})
			return
		}
		w.WriteHeader(result.Status)
		_, _ = w.Write(result.Body)
	})
}
