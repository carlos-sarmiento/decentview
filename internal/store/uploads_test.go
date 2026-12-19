package store

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"
)

const secretTcl = "clock 1\nsettings {\n\tmy_name {Jane Doe}\n\tdecent_login_email jane@example.com\n\tbean_brand Acme\n}\n"

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, path
}

func TestRecordUploadRedactsPayload(t *testing.T) {
	st, _ := openTestStore(t)
	ctx := context.Background()
	if err := st.RecordUpload(ctx, "h", []byte(secretTcl), UploadRejected, "x", nil); err != nil {
		t.Fatal(err)
	}
	recs, err := st.ListUploads(ctx, 0)
	if err != nil || len(recs) != 1 {
		t.Fatalf("ListUploads = %v, %v", recs, err)
	}
	if recs[0].SizeBytes != int64(len(secretTcl)) {
		t.Errorf("size_bytes = %d, want the received size %d", recs[0].SizeBytes, len(secretTcl))
	}
	p, err := st.UploadPayload(ctx, recs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(p, []byte("Jane")) || bytes.Contains(p, []byte("jane@example.com")) {
		t.Fatalf("stored payload not redacted:\n%s", p)
	}
	if !bytes.Contains(p, []byte("bean_brand Acme")) {
		t.Fatalf("redaction removed shot data:\n%s", p)
	}
}

func insertUploadAt(t *testing.T, st *Store, at time.Time, outcome string, payload []byte) int64 {
	t.Helper()
	res, err := st.db.Exec(`INSERT INTO uploads (received_at, content_hash, size_bytes, outcome, payload)
		VALUES (?, 'h', ?, ?, ?)`, at.Unix(), len(payload), outcome, payload)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestPruneUploadsRetention(t *testing.T) {
	st, _ := openTestStore(t)
	ctx := context.Background()
	now := time.Now()
	day := 24 * time.Hour

	recentImported := insertUploadAt(t, st, now.Add(-20*day), UploadImported, []byte("a"))
	oldImported := insertUploadAt(t, st, now.Add(-40*day), UploadImported, []byte("b"))
	recentRejected := insertUploadAt(t, st, now.Add(-1*day), UploadRejected, []byte("c"))
	oldRejected := insertUploadAt(t, st, now.Add(-8*day), UploadRejected, []byte("d"))
	oldDuplicate := insertUploadAt(t, st, now.Add(-8*day), UploadDuplicate, []byte("e"))

	if err := st.PruneUploads(ctx, now); err != nil {
		t.Fatal(err)
	}
	want := map[int64]bool{recentImported: true, oldImported: false, recentRejected: true, oldRejected: false, oldDuplicate: false}
	for id, keep := range want {
		p, err := st.UploadPayload(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if (p != nil) != keep {
			t.Errorf("upload %d payload kept = %v, want %v", id, p != nil, keep)
		}
	}
	// Audit rows themselves survive payload pruning.
	recs, _ := st.ListUploads(ctx, 200)
	if len(recs) != 5 {
		t.Errorf("rows = %d, want 5", len(recs))
	}
}

func TestPruneUploadsCaps(t *testing.T) {
	st, _ := openTestStore(t)
	ctx := context.Background()
	now := time.Now()
	big := make([]byte, MaxPayloadBytes/2+1)
	oldest := insertUploadAt(t, st, now.Add(-3*time.Second), UploadRejected, big)
	middle := insertUploadAt(t, st, now.Add(-2*time.Second), UploadRejected, big)
	newest := insertUploadAt(t, st, now.Add(-1*time.Second), UploadRejected, []byte("x"))
	if err := st.PruneUploads(ctx, now); err != nil {
		t.Fatal(err)
	}
	for id, keep := range map[int64]bool{oldest: false, middle: true, newest: true} {
		p, _ := st.UploadPayload(ctx, id)
		if (p != nil) != keep {
			t.Errorf("upload %d payload kept = %v, want %v", id, p != nil, keep)
		}
	}

	for i := 0; i < MaxUploadRecords+5; i++ {
		insertUploadAt(t, st, now, UploadRejected, nil)
	}
	if err := st.PruneUploads(ctx, now); err != nil {
		t.Fatal(err)
	}
	var n int
	st.db.QueryRow("SELECT COUNT(*) FROM uploads").Scan(&n)
	if n != MaxUploadRecords {
		t.Errorf("rows = %d, want %d", n, MaxUploadRecords)
	}
}

func TestOpenRedactsExistingPayloadsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	// Simulate a database written by an older build: unredacted payload,
	// user_version 0.
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id := insertUploadAt(t, st, time.Now(), UploadImported, []byte(secretTcl))
	if _, err := st.db.Exec("PRAGMA user_version = 0"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.UploadPayload(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(p, []byte("Jane")) || !bytes.Contains(p, []byte("bean_brand Acme")) {
		t.Fatalf("legacy payload not redacted correctly:\n%s", p)
	}
	var v int
	if err := st.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != payloadsRedactedVersion {
		t.Fatalf("user_version = %d, %v", v, err)
	}
}
