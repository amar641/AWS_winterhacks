// Package s3gw is an S3-compatible gateway in front of the Vyomanaut
// network. A client speaks the S3 API; each object is encrypted, erasure
// coded and spread over devices by the data owner (internal/deskowner).
package s3gw

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned by a Backend for a file it does not hold.
var ErrNotFound = errors.New("s3gw: not found")

// Backend stores whole files on the network.
type Backend interface {
	// Put stores data and returns the network's file id once it is stored.
	Put(ctx context.Context, name string, data []byte) (fileID string, err error)
	Get(ctx context.Context, fileID string) ([]byte, error)
	Delete(ctx context.Context, fileID string) error
}

// Owner is the part of deskowner.Owner the gateway uses.
type Owner interface {
	StartUpload(name string, data []byte) (OwnerJob, error)
	Jobs() []OwnerJob
	Retrieve(ctx context.Context, fileID string) (string, []byte, error)
	Delete(ctx context.Context, fileID string) error
}

// OwnerJob mirrors deskowner.Job.
type OwnerJob struct {
	ID, State, FileID, Error string
}

// OwnerBackend makes a Backend from an Owner. A Put returns after the
// upload has finished, as an S3 PUT must.
type OwnerBackend struct {
	O    Owner
	Poll time.Duration
}

func (b OwnerBackend) Put(ctx context.Context, name string, data []byte) (string, error) {
	job, err := b.O.StartUpload(name, data)
	if err != nil {
		return "", err
	}
	poll := b.Poll
	if poll == 0 {
		poll = 200 * time.Millisecond
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		for _, j := range b.O.Jobs() {
			if j.ID != job.ID {
				continue
			}
			switch j.State {
			case "done":
				return j.FileID, nil
			case "failed":
				return "", fmt.Errorf("upload failed: %s", j.Error)
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-t.C:
		}
	}
}

func (b OwnerBackend) Get(ctx context.Context, id string) ([]byte, error) {
	_, data, err := b.O.Retrieve(ctx, id)
	return data, err
}

func (b OwnerBackend) Delete(ctx context.Context, id string) error { return b.O.Delete(ctx, id) }
