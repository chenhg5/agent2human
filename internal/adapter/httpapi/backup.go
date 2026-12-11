package httpapi

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
)

// maxPolicyBytes bounds an uploaded policy pack.
const maxPolicyBytes = 4 << 20

// registerBackupRoutes adds policy export and import and whole backups:
// downloads and uploads for the page. Every route needs a signed-in
// session; restores and imports are recorded via web.
func registerBackupRoutes(mux *http.ServeMux, svc *app.Service) {
	mux.HandleFunc("GET /api/policy/export", func(w http.ResponseWriter, r *http.Request) {
		format := r.URL.Query().Get("format")
		if format == "" {
			format = "yaml"
		}
		if format != "yaml" && format != "json" {
			problem(w, r, http.StatusBadRequest, "invalid_format", "Unknown export format.", "Use format=yaml or format=json.")
			return
		}
		raw, err := svc.ExportPolicy(format)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		ctype := "application/yaml; charset=utf-8"
		if format == "json" {
			ctype = "application/json; charset=utf-8"
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Disposition", `attachment; filename="a2h-policy.`+format+`"`)
		w.Write(raw)
	})
	mux.HandleFunc("POST /api/policy/preview", func(w http.ResponseWriter, r *http.Request) {
		data, ok := readUpload(w, r, maxPolicyBytes, "a policy pack (YAML or JSON)")
		if !ok {
			return
		}
		name := uploadName(r, "policy.yaml")
		v, err := svc.ValidatePack(data, name)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		plan, err := svc.ApplyPack(data, name, app.ApplyOptions{DryRun: true})
		respond(w, r, map[string]any{"validate": v, "apply": plan}, err)
	})
	mux.HandleFunc("POST /api/policy/apply", func(w http.ResponseWriter, r *http.Request) {
		data, ok := readUpload(w, r, maxPolicyBytes, "a policy pack (YAML or JSON)")
		if !ok {
			return
		}
		v, err := svc.ApplyPack(data, uploadName(r, "policy.yaml"), app.ApplyOptions{Confirm: flag(r, "confirm")})
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/backup", func(w http.ResponseWriter, r *http.Request) {
		// Written to a private file first, so a failure is an error answer
		// rather than a cut-off download.
		f, err := os.CreateTemp(svc.Home, ".download-*.tar.gz")
		if err != nil {
			problem(w, r, http.StatusInternalServerError, "internal", "The backup could not be written.", "Check that the a2h home is writable.")
			return
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if _, err := svc.WriteBackup(f); err != nil {
			respond(w, r, nil, err)
			return
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			problem(w, r, http.StatusInternalServerError, "internal", "The backup could not be read back.", "Try again.")
			return
		}
		name := "a2h-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		io.Copy(w, f)
	})
	mux.HandleFunc("POST /api/backup/preview", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RestoreBackup(http.MaxBytesReader(w, r.Body, app.MaxBackupBytes), uploadName(r, "upload.tar.gz"), app.RestoreOptions{DryRun: true})
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/backup/restore", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RestoreBackup(http.MaxBytesReader(w, r.Body, app.MaxBackupBytes), uploadName(r, "upload.tar.gz"), app.RestoreOptions{Confirm: flag(r, "confirm")})
		respond(w, r, v, err)
	})
}

// readUpload reads a request body of at most limit bytes.
func readUpload(w http.ResponseWriter, r *http.Request, limit int64, what string) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		problem(w, r, http.StatusRequestEntityTooLarge, "upload_too_large", "The upload is too large or could not be read.", "Send "+what+" of at most "+sizeText(limit)+" as the request body.")
		return nil, false
	}
	if len(data) == 0 {
		problem(w, r, http.StatusBadRequest, "empty_upload", "Nothing was uploaded.", "Send "+what+" as the request body.")
		return nil, false
	}
	return data, true
}

// uploadName is the uploaded file's name for records (?name=), without
// any directory.
func uploadName(r *http.Request, fallback string) string {
	if n := filepath.Base(r.URL.Query().Get("name")); n != "." && n != "/" && n != "" {
		return n
	}
	return fallback
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatInt(n>>30, 10) + " GB"
	case n >= 1<<20:
		return strconv.FormatInt(n>>20, 10) + " MB"
	}
	return strconv.FormatInt(n>>10, 10) + " KB"
}
