// 分块上传的 HTTP 协议。Resumable upload routing and offset negotiation.
package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/google/uuid"
)

// 请求体在会话锁外读取，写入前再次核对登录状态。
// Read bounded chunks outside the session lock and recheck credentials before writing.
func (a *Server) upload(w http.ResponseWriter, r *http.Request, origin string) {
	cookie, err := r.Cookie("hm_session")
	if err != nil {
		respond(w, 401, "locked", nil)
		return
	}
	authenticated := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.session == "" || cookie.Value != a.session || time.Now().After(a.expires) {
			respond(w, 401, "locked", nil)
			return false
		}
		if r.Header.Get("X-HomeMemo-CSRF") != a.csrf {
			respond(w, 403, "denied", nil)
			return false
		}
		return true
	}
	if !authenticated() {
		return
	}
	if h := r.Header.Get("Origin"); h != origin && !(r.Method == "HEAD" && h == "") {
		respond(w, 403, "denied", nil)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
	var action, id string
	var offset int64
	var chunk []byte
	var info database.UploadInfo
	if len(parts) > 1 {
		id = parts[1]
		if len(id) != 36 || uuid.Validate(id) != nil {
			respond(w, 404, "missing", nil)
			return
		}
	}
	switch {
	case len(parts) == 1 && r.Method == "POST":
		action = "begin"
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Content-Type") != "application/json" || !decode(r, &info) {
			respond(w, 400, "invalid", nil)
			return
		}
	case len(parts) == 2 && r.Method == "HEAD":
		action = "status"
	case len(parts) == 2 && r.Method == "PATCH":
		action = "append"
		offset, err = strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if err != nil || offset < 0 || r.Header.Get("Content-Type") != "application/offset+octet-stream" {
			respond(w, 400, "invalid", nil)
			return
		}
		if r.ContentLength > database.ChunkSize {
			respond(w, 413, "invalid", nil)
			return
		}
		chunk, err = io.ReadAll(http.MaxBytesReader(w, r.Body, database.ChunkSize))
		if err != nil || len(chunk) == 0 {
			respond(w, 413, "invalid", nil)
			return
		}
	case len(parts) == 3 && parts[2] == "complete" && r.Method == "POST":
		action = "complete"
	default:
		respond(w, 404, "missing", nil)
		return
	}
	if !authenticated() {
		return
	}
	u, err := a.service.Upload(r.Context(), cookie.Value, action, id, info, offset, chunk)
	switch {
	case errors.Is(err, database.ErrUploadConflict):
		w.Header().Set("Upload-Offset", strconv.FormatInt(u.Offset, 10))
		respond(w, 409, "offset", nil)
	case errors.Is(err, database.ErrUploadMissing):
		respond(w, 404, "missing", nil)
	case errors.Is(err, database.ErrUploadLimit):
		respond(w, 409, "quota", nil)
	case errors.Is(err, photo.ErrDamaged):
		respond(w, 422, "checksum", nil)
	case errors.Is(err, photo.ErrLimit) || errors.Is(err, video.ErrLimit):
		respond(w, 413, "tooLarge", nil)
	case err != nil:
		reject(w, err)
	default:
		w.Header().Set("Upload-Offset", strconv.FormatInt(u.Offset, 10))
		w.Header().Set("Upload-Length", strconv.FormatInt(u.Info.Size, 10))
		if action == "status" || action == "append" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		respond(w, 200, "ok", result{"upload": u})
	}
}
