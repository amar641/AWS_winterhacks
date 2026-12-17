package s3gw

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Gateway serves the S3 API (path-style) over a Backend.
type Gateway struct {
	Creds    Credentials
	Backend  Backend
	Index    *Index
	MaxBytes int64 // largest object accepted
	Timeout  time.Duration
}

type s3Error struct {
	XMLName   xml.Name `xml:"Error"`
	Code      string
	Message   string
	Resource  string
	RequestID string `xml:"RequestId"`
}

func fail(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_ = xml.NewEncoder(w).Encode(s3Error{Code: code, Message: msg, Resource: r.URL.Path, RequestID: "vyomanaut"})
}

func writeXML(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(v)
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := g.Creds.verifyV4(r); err != nil {
		fail(w, r, 403, "SignatureDoesNotMatch", err.Error())
		return
	}
	ctx := r.Context()
	if g.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.Timeout)
		defer cancel()
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	switch {
	case bucket == "":
		g.listBuckets(w, r)
	case key == "":
		g.bucketOp(w, r, bucket)
	default:
		g.objectOp(ctx, w, r, bucket, key)
	}
}

func (g *Gateway) listBuckets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, r, 405, "MethodNotAllowed", "method not allowed")
		return
	}
	type b struct {
		Name         string
		CreationDate string
	}
	names, created := g.Index.BucketNames()
	res := struct {
		XMLName xml.Name `xml:"ListAllMyBucketsResult"`
		Buckets struct{ Bucket []b }
	}{}
	for _, n := range names {
		res.Buckets.Bucket = append(res.Buckets.Bucket, b{n, created[n].Format(time.RFC3339)})
	}
	writeXML(w, res)
}

func (g *Gateway) bucketOp(w http.ResponseWriter, r *http.Request, bucket string) {
	switch r.Method {
	case http.MethodPut:
		_ = g.Index.MakeBucket(bucket)
		w.Header().Set("Location", "/"+bucket)
		w.WriteHeader(200)
	case http.MethodHead:
		if !g.Index.HasBucket(bucket) {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(200)
	case http.MethodDelete:
		ok, _ := g.Index.DeleteBucket(bucket)
		if !ok {
			fail(w, r, 409, "BucketNotEmpty", "the bucket is not empty")
			return
		}
		w.WriteHeader(204)
	case http.MethodGet:
		g.listObjects(w, r, bucket)
	default:
		fail(w, r, 405, "MethodNotAllowed", "method not allowed")
	}
}

func (g *Gateway) listObjects(w http.ResponseWriter, r *http.Request, bucket string) {
	if !g.Index.HasBucket(bucket) {
		fail(w, r, 404, "NoSuchBucket", "the bucket does not exist")
		return
	}
	q := r.URL.Query()
	prefix, delim := q.Get("prefix"), q.Get("delimiter")
	after := q.Get("start-after")
	if t := q.Get("continuation-token"); t != "" {
		after = t
	}
	if m := q.Get("marker"); m != "" {
		after = m
	}
	max := 1000
	if n, err := strconv.Atoi(q.Get("max-keys")); err == nil && n >= 0 && n < max {
		max = n
	}
	type content struct {
		Key          string
		LastModified string
		ETag         string
		Size         int64
		StorageClass string
	}
	type cp struct{ Prefix string }
	res := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		Name, Prefix          string
		Delimiter             string `xml:",omitempty"`
		KeyCount, MaxKeys     int
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		NextMarker            string `xml:",omitempty"`
		Contents              []content
		CommonPrefixes        []cp
	}{Name: bucket, Prefix: prefix, Delimiter: delim, MaxKeys: max}
	seen := map[string]bool{}
	last := ""
	for _, o := range g.Index.List(bucket, prefix, after) {
		if res.KeyCount >= max {
			res.IsTruncated = true
			res.NextContinuationToken, res.NextMarker = last, last
			break
		}
		if delim != "" {
			if rest := strings.TrimPrefix(o.Key, prefix); strings.Contains(rest, delim) {
				p := prefix + rest[:strings.Index(rest, delim)+len(delim)]
				if !seen[p] {
					seen[p] = true
					res.CommonPrefixes = append(res.CommonPrefixes, cp{p})
					res.KeyCount++
				}
				last = p
				continue
			}
		}
		res.Contents = append(res.Contents, content{o.Key, o.LastModified.Format(time.RFC3339), `"` + o.ETag + `"`, o.Size, "STANDARD"})
		res.KeyCount++
		last = o.Key
	}
	writeXML(w, res)
}

func (g *Gateway) objectOp(ctx context.Context, w http.ResponseWriter, r *http.Request, bucket, key string) {
	if !g.Index.HasBucket(bucket) {
		fail(w, r, 404, "NoSuchBucket", "the bucket does not exist")
		return
	}
	switch r.Method {
	case http.MethodPut:
		g.put(ctx, w, r, bucket, key)
	case http.MethodGet, http.MethodHead:
		o, ok := g.Index.Get(bucket, key)
		if !ok {
			fail(w, r, 404, "NoSuchKey", "the key does not exist")
			return
		}
		h := w.Header()
		h.Set("ETag", `"`+o.ETag+`"`)
		h.Set("Last-Modified", o.LastModified.UTC().Format(http.TimeFormat))
		h.Set("Content-Type", o.ContentType)
		h.Set("Content-Length", strconv.FormatInt(o.Size, 10))
		if r.Method == http.MethodHead {
			return
		}
		data, err := g.Backend.Get(ctx, o.FileID)
		if err != nil {
			log.Printf("[S3] get %s/%s: %v", bucket, key, err)
			fail(w, r, 503, "ServiceUnavailable", "could not gather the object from the network")
			return
		}
		_, _ = w.Write(data)
	case http.MethodDelete:
		o, ok, _ := g.Index.Remove(bucket, key)
		if ok {
			if err := g.Backend.Delete(ctx, o.FileID); err != nil {
				log.Printf("[S3] delete %s/%s: %v", bucket, key, err)
			}
		}
		w.WriteHeader(204) // S3 answers 204 even for a missing key
	default:
		fail(w, r, 405, "MethodNotAllowed", "method not allowed")
	}
}

func (g *Gateway) put(ctx context.Context, w http.ResponseWriter, r *http.Request, bucket, key string) {
	limit := g.MaxBytes
	var data []byte
	var err error
	if enc := r.Header.Get("X-Amz-Content-Sha256"); strings.HasPrefix(enc, "STREAMING-") || strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") {
		data, err = decodeAwsChunked(r.Body, limit)
	} else {
		data, err = io.ReadAll(io.LimitReader(r.Body, limit+1))
		if err == nil && int64(len(data)) > limit {
			err = errTooLarge
		}
		if want := r.Header.Get("X-Amz-Content-Sha256"); err == nil && len(want) == 64 && want != sha256Hex(data) {
			fail(w, r, 400, "XAmzContentSHA256Mismatch", "payload hash does not match")
			return
		}
	}
	if errors.Is(err, errTooLarge) {
		fail(w, r, 400, "EntityTooLarge", "the object is larger than this gateway accepts")
		return
	}
	if err != nil {
		fail(w, r, 400, "IncompleteBody", err.Error())
		return
	}
	if len(data) == 0 {
		fail(w, r, 400, "InvalidRequest", "empty objects are not supported yet")
		return
	}
	sum := md5.Sum(data)
	etag := hex.EncodeToString(sum[:])
	id, err := g.Backend.Put(ctx, key, data)
	if err != nil {
		log.Printf("[S3] put %s/%s: %v", bucket, key, err)
		fail(w, r, 503, "ServiceUnavailable", err.Error())
		return
	}
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		ct = "binary/octet-stream"
	}
	old, replaced, _ := g.Index.Put(Object{Bucket: bucket, Key: key, FileID: id, Size: int64(len(data)), ETag: etag, ContentType: ct, LastModified: time.Now().UTC()})
	if replaced {
		_ = g.Backend.Delete(ctx, old.FileID)
	}
	w.Header().Set("ETag", `"`+etag+`"`)
	w.WriteHeader(200)
}
