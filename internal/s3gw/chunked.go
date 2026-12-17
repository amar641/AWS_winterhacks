package s3gw

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// decodeAwsChunked reads the body of an aws-chunked upload (the format the
// AWS CLI and SDKs use for streaming and trailing-checksum uploads) and
// returns the payload. Per-chunk signatures and trailers are skipped; the
// request itself is already authenticated by its header signature.
func decodeAwsChunked(r io.Reader, limit int64) ([]byte, error) {
	br := bufio.NewReader(r)
	var out []byte
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("chunk header: %w", err)
		}
		size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(size, 16, 64)
		if err != nil || n < 0 {
			return nil, errors.New("bad chunk size")
		}
		if n == 0 {
			return out, nil // trailers, if any, are ignored
		}
		if int64(len(out))+n > limit {
			return nil, errTooLarge
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, fmt.Errorf("chunk data: %w", err)
		}
		out = append(out, buf...)
		if _, err := br.Discard(2); err != nil { // CRLF after data
			return nil, fmt.Errorf("chunk end: %w", err)
		}
	}
}

var errTooLarge = errors.New("object too large")
