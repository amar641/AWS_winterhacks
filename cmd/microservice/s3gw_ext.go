package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/amar641/AWS_winterhacks/internal/deskowner"
	"github.com/amar641/AWS_winterhacks/internal/s3gw"
)

// ownerAdapter lets the desk's data owner serve as the gateway's backend.
type ownerAdapter struct{ o *deskowner.Owner }

func (a ownerAdapter) StartUpload(name string, data []byte) (s3gw.OwnerJob, error) {
	j, err := a.o.StartUpload(name, data)
	return s3gw.OwnerJob{ID: j.ID, State: j.State, FileID: j.FileID, Error: j.Error}, err
}

func (a ownerAdapter) Jobs() []s3gw.OwnerJob {
	var out []s3gw.OwnerJob
	for _, j := range a.o.Jobs() {
		out = append(out, s3gw.OwnerJob{ID: j.ID, State: j.State, FileID: j.FileID, Error: j.Error})
	}
	return out
}

func (a ownerAdapter) Retrieve(ctx context.Context, id string) (string, []byte, error) {
	return a.o.Retrieve(ctx, id)
}

func (a ownerAdapter) Delete(ctx context.Context, id string) error { return a.o.Delete(ctx, id) }

// startS3Gateway serves the S3 API on VYOMANAUT_S3_ADDR (for example :9000)
// when it and the access keys are set. It returns the server, or nil.
func startS3Gateway(owner *deskowner.Owner) *http.Server {
	addr := os.Getenv("VYOMANAUT_S3_ADDR")
	if addr == "" || owner == nil {
		return nil
	}
	ak, sk := os.Getenv("VYOMANAUT_S3_ACCESS_KEY"), os.Getenv("VYOMANAUT_S3_SECRET_KEY")
	if ak == "" || sk == "" {
		log.Printf("[S3] VYOMANAUT_S3_ADDR is set but VYOMANAUT_S3_ACCESS_KEY / VYOMANAUT_S3_SECRET_KEY are not; gateway not started")
		return nil
	}
	idx, err := s3gw.OpenIndex(filepath.Join(deskOwnerDir(), "s3-index.json"))
	if err != nil {
		log.Printf("[S3] open index: %v", err)
		return nil
	}
	max := int64(deskowner.MaxFileBytes)
	if v, err := strconv.ParseInt(os.Getenv("VYOMANAUT_S3_MAX_BYTES"), 10, 64); err == nil && v > 0 && v < max {
		max = v
	}
	gw := &s3gw.Gateway{
		Creds:    s3gw.Credentials{AccessKey: ak, SecretKey: sk},
		Backend:  s3gw.OwnerBackend{O: ownerAdapter{owner}},
		Index:    idx,
		MaxBytes: max,
		Timeout:  10 * time.Minute,
	}
	srv := &http.Server{Addr: addr, Handler: gw, ReadHeaderTimeout: 15 * time.Second}
	go func() {
		log.Printf("[S3] gateway listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[S3] ListenAndServe: %v", err)
		}
	}()
	return srv
}
