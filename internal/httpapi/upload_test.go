// 上传断线、换账号、重启与完整性测试。Upload isolation, restart and integrity tests.
package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func TestUploadRestart(t *testing.T) {
	const password = "synthetic archive test"
	const base = "http://" + Address
	dir := t.TempDir()
	settings, folder := filepath.Join(dir, "settings"), filepath.Join(dir, "archive")
	if err := location.Save(settings, folder, ""); err != nil {
		t.Fatal(err)
	}
	db, err := OpenArchive(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	service := auth.New(db)
	key, err := service.Create(t.Context(), password, password)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := service.SavePerson(t.Context(), key, person.Profile{Name: "owner"})
	viewer, _ := service.SavePerson(t.Context(), key, person.Profile{Name: "reader"})
	if service.BindOwner(t.Context(), key, owner.ID, true) != nil || service.VerifyMember(t.Context(), key, viewer.ID, "viewer", password, password, true) != nil {
		t.Fatal("member")
	}
	server := New(service)
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body []byte, offset int64, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, base+"/api/v1/"+path, bytes.NewReader(body))
		if method != "HEAD" {
			r.Header.Set("Origin", base)
		}
		r.Header.Set("X-HomeMemo-CSRF", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		if method == "PATCH" {
			r.Header.Set("Content-Type", "application/offset+octet-stream")
			r.Header.Set("Upload-Offset", strconv.FormatInt(offset, 10))
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s at %d: %d %s", method, path, offset, w.Code, w.Body.String())
		}
		return w
	}
	login := func(member bool) {
		fields := map[string]string{"password": password}
		if member {
			fields["login"] = "viewer"
		}
		csrf = server.bootstrap
		body, _ := json.Marshal(fields)
		w := call("POST", "login", body, 0, 200)
		cookie = w.Result().Cookies()[0]
		var out struct{ Token string }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		csrf = out.Token
	}
	login(false)
	// 可选的大文件走同一 HTTP 处理链，全程不在内存中构造整份文件。
	// Stream the opt-in 10 GB fixture through the real handler in bounded buffers.
	size := int64(173)
	if os.Getenv("HOMEMEMO_LARGE_UPLOAD") == "1" {
		size = 10_000_000_000
	}
	block := make([]byte, min(size/2, database.ChunkSize))
	copy(block, "0000ftypisom")
	h := sha256.New()
	for n := size; n > 0; n -= int64(len(block)) {
		h.Write(block[:min(n, int64(len(block)))])
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	start := func(sum string) string {
		body, _ := json.Marshal(database.UploadInfo{Name: "家庭.mp4", Size: size, Digest: sum})
		w := call("POST", "uploads", body, 0, 200)
		var result struct{ Upload database.Upload }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Upload.ID == "" {
			t.Fatal(w.Body.String())
		}
		return "uploads/" + result.Upload.ID
	}
	path := start(digest)
	call("PATCH", path, block, 0, 204)
	call("PATCH", path, block, 0, 409)
	call("POST", path+"/complete", nil, 0, 409)
	login(true)
	call("HEAD", path, nil, 0, 403)
	call("PATCH", path, block, int64(len(block)), 403)
	call("POST", path+"/complete", nil, 0, 403)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = OpenArchive(settings)
	if err != nil {
		t.Fatal(err)
	}
	service = auth.New(db)
	server = New(service)
	call("HEAD", path, nil, 0, 401)
	login(false)
	if start(digest) != path {
		t.Fatal("lost checkpoint")
	}
	w := call("HEAD", path, nil, 0, 204)
	offset, err := strconv.ParseInt(w.Header().Get("Upload-Offset"), 10, 64)
	if err != nil || offset != int64(len(block)) {
		t.Fatal("wrong offset")
	}
	for offset < size {
		data := block[:min(size-offset, int64(len(block)))]
		call("PATCH", path, data, offset, 204)
		offset += int64(len(data))
	}
	complete := func() string { return call("POST", path+"/complete", nil, 0, 200).Body.String() }
	if complete() != complete() {
		t.Fatal("completion created another asset")
	}
	f, err := os.Open(filepath.Join(folder, "originals", digest))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h.Reset()
	if n, err := io.Copy(h, f); err != nil || n != size || fmt.Sprintf("%x", h.Sum(nil)) != digest {
		t.Fatal("published bytes changed")
	}
	if size < 1000 {
		bad := start(fmt.Sprintf("%064x", 1))
		call("PATCH", bad, make([]byte, size), 0, 204)
		call("POST", bad+"/complete", nil, 0, 422)
		call("HEAD", bad, nil, 0, 404)
	}
	list, err := service.Videos(t.Context(), server.session)
	if err != nil || len(list) != 1 {
		t.Fatal("incorrect asset count", err)
	}
}
