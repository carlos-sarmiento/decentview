package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-sarmiento/decentview/internal/parser"
	"github.com/carlos-sarmiento/decentview/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("opening store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(New(st, logger, nil, nil))
	t.Cleanup(ts.Close)
	return ts
}

// uploadDE1Style mimics the DE1 app: multipart/form-data with a "file"
// part and Basic auth credentials that must be ignored.
func uploadDE1Style(t *testing.T, url string, payload []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "file.shot")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(payload)
	mw.Close()

	req, err := http.NewRequest("POST", url+"/api/shots/upload", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth("dummy@example.com", "hunter2")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func sampleShot(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "parser", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUploadListGetAnalytics(t *testing.T) {
	ts := newTestServer(t)

	// Upload two distinct shots the way the DE1 app does.
	for _, name := range []string{"20211019T100744.json", "20210921T085910.shot"} {
		resp := uploadDE1Style(t, ts.URL, sampleShot(t, name))
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("upload %s: status %d: %s", name, resp.StatusCode, body)
		}
		var out struct {
			ID *int64 `json:"id"`
		}
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out.ID == nil {
			t.Fatalf("upload %s: no id in response", name)
		}
	}

	// Duplicate upload: 200 (DE1 app retries on non-200) but flagged.
	resp := uploadDE1Style(t, ts.URL, sampleShot(t, "20211019T100744.json"))
	var dup struct {
		Duplicate bool `json:"duplicate"`
	}
	json.NewDecoder(resp.Body).Decode(&dup)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !dup.Duplicate {
		t.Errorf("duplicate upload: status %d duplicate=%v", resp.StatusCode, dup.Duplicate)
	}

	// Garbage: rejected.
	resp = uploadDE1Style(t, ts.URL, []byte("not a shot"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("garbage upload: status %d, want 422", resp.StatusCode)
	}

	// List: both shots, newest first.
	var list struct {
		Shots []store.ShotSummary `json:"shots"`
		Total int                 `json:"total"`
	}
	getJSON(t, ts.URL+"/api/shots", &list)
	if list.Total != 2 || len(list.Shots) != 2 {
		t.Fatalf("list: total=%d len=%d, want 2/2", list.Total, len(list.Shots))
	}
	if list.Shots[0].Clock < list.Shots[1].Clock {
		t.Error("list not sorted newest first")
	}

	// Filter by search term unique to the JSON sample's bean brand.
	getJSON(t, ts.URL+"/api/shots?q=BeBerry", &list)
	if list.Total != 1 {
		t.Errorf("search: total=%d, want 1", list.Total)
	}

	// Detail carries series and profile.
	var detail store.ShotDetail
	getJSON(t, fmt.Sprintf("%s/api/shots/%d", ts.URL, list.Shots[0].ID), &detail)
	if len(detail.Series.Elapsed) == 0 || len(detail.Series.Pressure) == 0 {
		t.Error("detail missing series data")
	}
	if detail.Profile == nil {
		t.Error("detail missing profile")
	}

	// Raw-body upload (curl backfill path) with a third sample.
	resp, err := http.Post(ts.URL+"/api/shots/upload", "application/octet-stream",
		bytes.NewReader(sampleShot(t, "20240202T063530.shot")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("raw-body upload: status %d", resp.StatusCode)
	}

	// Analytics reflects all three shots.
	var an store.Analytics
	getJSON(t, ts.URL+"/api/analytics", &an)
	if an.TotalShots != 3 {
		t.Errorf("analytics total=%d, want 3", an.TotalShots)
	}
	if len(an.Weekly) == 0 {
		t.Error("analytics has no weekly buckets")
	}

	// Filter options include the profile from the JSON sample.
	var fo store.FilterOptions
	getJSON(t, ts.URL+"/api/filters", &fo)
	if len(fo.Profiles) == 0 {
		t.Error("no profile filter options")
	}

	// 404 for missing shot.
	r, _ := http.Get(ts.URL + "/api/shots/99999")
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Errorf("missing shot: status %d, want 404", r.StatusCode)
	}

	// Upload audit trail recorded every attempt above: 3 imports,
	// 1 duplicate, 1 rejection.
	var ul struct {
		Uploads []store.UploadRecord `json:"uploads"`
	}
	getJSON(t, ts.URL+"/api/uploads", &ul)
	counts := map[string]int{}
	for _, u := range ul.Uploads {
		counts[u.Outcome]++
	}
	if counts[store.UploadImported] != 3 || counts[store.UploadDuplicate] != 1 || counts[store.UploadRejected] != 1 {
		t.Errorf("upload audit counts = %v, want 3 imported / 1 duplicate / 1 rejected", counts)
	}

	// Recorded payloads are retrievable, with personal and account
	// settings redacted.
	if len(ul.Uploads) > 0 {
		last := ul.Uploads[len(ul.Uploads)-1] // oldest = first upload (JSON sample)
		pr, err := http.Get(fmt.Sprintf("%s/api/uploads/%d/payload", ts.URL, last.ID))
		if err != nil {
			t.Fatal(err)
		}
		defer pr.Body.Close()
		body, _ := io.ReadAll(pr.Body)
		if pr.StatusCode != http.StatusOK {
			t.Fatalf("payload fetch: status %d", pr.StatusCode)
		}
		if !bytes.Equal(body, parser.RedactPayload(sampleShot(t, "20211019T100744.json"))) {
			t.Error("stored payload differs from the redacted upload")
		}
		if bytes.Contains(body, []byte("Miha Rekar")) || bytes.Contains(body, []byte("FF:57:A4:60:B4:88")) {
			t.Error("stored payload still contains personal settings")
		}
	}
}

func TestBulkDeleteShots(t *testing.T) {
	ts := newTestServer(t)
	for _, name := range []string{"20211019T100744.json", "20210921T085910.shot"} {
		resp := uploadDE1Style(t, ts.URL, sampleShot(t, name))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("upload %s: status %d", name, resp.StatusCode)
		}
	}

	var list struct {
		Shots []store.ShotSummary `json:"shots"`
		Total int                 `json:"total"`
	}
	getJSON(t, ts.URL+"/api/shots", &list)
	if len(list.Shots) != 2 {
		t.Fatalf("shots before delete = %d, want 2", len(list.Shots))
	}

	request := func(body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodDelete, ts.URL+"/api/shots", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := request(`{"ids":[]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty bulk delete: status %d, want 400", resp.StatusCode)
	}
	resp = request(`{"ids":[-1]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid bulk delete id: status %d, want 400", resp.StatusCode)
	}

	resp = request(fmt.Sprintf(`{"ids":[%d,%d,%d]}`,
		list.Shots[0].ID, list.Shots[1].ID, list.Shots[0].ID))
	var result struct {
		Deleted int64 `json:"deleted"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		resp.Body.Close()
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || result.Deleted != 2 {
		t.Fatalf("bulk delete: status %d deleted=%d, want 200/2", resp.StatusCode, result.Deleted)
	}

	getJSON(t, ts.URL+"/api/shots", &list)
	if list.Total != 0 || len(list.Shots) != 0 {
		t.Fatalf("shots after delete: total=%d len=%d, want 0/0", list.Total, len(list.Shots))
	}
}

func getJSON(t *testing.T, url string, v any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s: status %d: %s", url, resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("GET %s: decoding: %v", url, err)
	}
}
