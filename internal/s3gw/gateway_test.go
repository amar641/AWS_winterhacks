package s3gw

import (
	"bytes"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testCreds = Credentials{"AKIDEXAMPLE", "secret"}

// sign adds a SigV4 header the way an S3 client does.
func sign(t *testing.T, r *http.Request, body []byte, payloadHash string) {
	t.Helper()
	now := time.Now().UTC()
	date, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	if payloadHash == "" {
		payloadHash = sha256Hex(body)
	}
	r.Header.Set("X-Amz-Date", stamp)
	r.Header.Set("X-Amz-Content-Sha256", payloadHash)
	signed := "host;x-amz-content-sha256;x-amz-date"
	canon := strings.Join([]string{r.Method, canonicalPath(r), canonicalQuery(r.URL.Query()),
		"host:" + r.Host + "\nx-amz-content-sha256:" + payloadHash + "\nx-amz-date:" + stamp + "\n", signed, payloadHash}, "\n")
	scope := date + "/us-east-1/s3/aws4_request"
	sts := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + sha256Hex([]byte(canon))
	k := hmacSHA([]byte("AWS4"+testCreds.SecretKey), date)
	k = hmacSHA(hmacSHA(hmacSHA(k, "us-east-1"), "s3"), "aws4_request")
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+testCreds.AccessKey+"/"+scope+
		", SignedHeaders="+signed+", Signature="+hex.EncodeToString(hmacSHA(k, sts)))
}

func do(t *testing.T, srv *httptest.Server, method, path string, body []byte, hash string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
	sign(t, req, body, hash)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func newTestGW(t *testing.T) (*httptest.Server, *MemBackend) {
	ix, _ := OpenIndex("")
	be := &MemBackend{}
	srv := httptest.NewServer(&Gateway{Creds: testCreds, Backend: be, Index: ix, MaxBytes: 1 << 20})
	t.Cleanup(srv.Close)
	return srv, be
}

func TestPutGetListDelete(t *testing.T) {
	srv, be := newTestGW(t)
	if r, _ := do(t, srv, "PUT", "/photos", nil, ""); r.StatusCode != 200 {
		t.Fatalf("make bucket: %d", r.StatusCode)
	}
	data := []byte("hello winter")
	r, _ := do(t, srv, "PUT", "/photos/a/b one.txt", data, "")
	if r.StatusCode != 200 || r.Header.Get("ETag") == "" {
		t.Fatalf("put: %d", r.StatusCode)
	}
	r, got := do(t, srv, "GET", "/photos/a/b one.txt", nil, "")
	if r.StatusCode != 200 || !bytes.Equal(got, data) {
		t.Fatalf("get: %d %q", r.StatusCode, got)
	}
	if r, _ = do(t, srv, "HEAD", "/photos/a/b one.txt", nil, ""); r.Header.Get("Content-Length") != "12" {
		t.Fatalf("head length %q", r.Header.Get("Content-Length"))
	}
	_, list := do(t, srv, "GET", "/photos?list-type=2&prefix=a/&delimiter=/", nil, "")
	if !strings.Contains(string(list), "<Key>a/b one.txt</Key>") {
		t.Fatalf("list: %s", list)
	}
	_, list = do(t, srv, "GET", "/photos?list-type=2&delimiter=/", nil, "")
	if !strings.Contains(string(list), "<Prefix>a/</Prefix>") {
		t.Fatalf("common prefix: %s", list)
	}
	do(t, srv, "PUT", "/photos/a/b one.txt", []byte("v2"), "") // overwrite frees the old file
	if be.Len() != 1 {
		t.Fatalf("backend holds %d files after overwrite, want 1", be.Len())
	}
	if r, _ = do(t, srv, "DELETE", "/photos/a/b one.txt", nil, ""); r.StatusCode != 204 || be.Len() != 0 {
		t.Fatalf("delete: %d, backend %d", r.StatusCode, be.Len())
	}
	if r, _ = do(t, srv, "GET", "/photos/a/b one.txt", nil, ""); r.StatusCode != 404 {
		t.Fatalf("get after delete: %d", r.StatusCode)
	}
}

func TestBadSignatureAndKey(t *testing.T) {
	srv, _ := newTestGW(t)
	req, _ := http.NewRequest("GET", srv.URL+"/", nil)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("unsigned: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("GET", srv.URL+"/", nil)
	sign(t, req, nil, "")
	req.Header.Set("Authorization", strings.Replace(req.Header.Get("Authorization"), "Signature=", "Signature=00", 1))
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("bad signature: %d", resp.StatusCode)
	}
}

func TestAwsChunkedAndTooLarge(t *testing.T) {
	srv, _ := newTestGW(t)
	do(t, srv, "PUT", "/b", nil, "")
	body := []byte("5;chunk-signature=x\r\nhello\r\n6;chunk-signature=y\r\n world\r\n0;chunk-signature=z\r\n\r\n")
	if r, _ := do(t, srv, "PUT", "/b/k", body, "STREAMING-AWS4-HMAC-SHA256-PAYLOAD"); r.StatusCode != 200 {
		t.Fatalf("chunked put: %d", r.StatusCode)
	}
	if _, got := do(t, srv, "GET", "/b/k", nil, ""); string(got) != "hello world" {
		t.Fatalf("chunked body stored as %q", got)
	}
	if r, _ := do(t, srv, "PUT", "/b/big", make([]byte, 2<<20), ""); r.StatusCode != 400 {
		t.Fatalf("too large: %d", r.StatusCode)
	}
	if r, _ := do(t, srv, "PUT", "/b/x", []byte("data"), strings.Repeat("0", 64)); r.StatusCode != 400 {
		t.Fatalf("hash mismatch: %d", r.StatusCode)
	}
}

func TestIndexPersists(t *testing.T) {
	p := t.TempDir() + "/idx.json"
	ix, _ := OpenIndex(p)
	_ = ix.MakeBucket("b")
	_, _, _ = ix.Put(Object{Bucket: "b", Key: "k", FileID: "f"})
	ix2, err := OpenIndex(p)
	if err != nil {
		t.Fatal(err)
	}
	if o, ok := ix2.Get("b", "k"); !ok || o.FileID != "f" {
		t.Fatal("object lost after reopen")
	}
}
