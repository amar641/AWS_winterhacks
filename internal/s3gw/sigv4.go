package s3gw

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Credentials is the one access key the gateway accepts.
type Credentials struct{ AccessKey, SecretKey string }

var errAuth = errors.New("signature does not match")

func hmacSHA(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

func sha256Hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// verifyV4 checks an Authorization-header SigV4 signature (service "s3").
func (c Credentials) verifyV4(r *http.Request) error {
	auth := r.Header.Get("Authorization")
	const pfx = "AWS4-HMAC-SHA256 "
	if !strings.HasPrefix(auth, pfx) {
		return errors.New("missing or unsupported Authorization header")
	}
	f := map[string]string{}
	for _, p := range strings.Split(auth[len(pfx):], ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok {
			f[k] = v
		}
	}
	cred := strings.Split(f["Credential"], "/") // key/date/region/service/aws4_request
	if len(cred) != 5 || cred[0] != c.AccessKey || cred[3] != "s3" {
		return errors.New("unknown access key")
	}
	amzDate := r.Header.Get("X-Amz-Date")
	t, err := time.Parse("20060102T150405Z", amzDate)
	if err != nil || !strings.HasPrefix(amzDate, cred[1]) {
		return errors.New("bad X-Amz-Date")
	}
	if d := time.Since(t); d > 15*time.Minute || d < -15*time.Minute {
		return errors.New("request time too far from server time")
	}
	signed := strings.Split(f["SignedHeaders"], ";")
	var ch strings.Builder
	for _, h := range signed {
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		ch.WriteString(h + ":" + strings.Join(strings.Fields(v), " ") + "\n")
	}
	payload := r.Header.Get("X-Amz-Content-Sha256")
	if payload == "" {
		payload = "UNSIGNED-PAYLOAD"
	}
	canon := strings.Join([]string{r.Method, canonicalPath(r), canonicalQuery(r.URL.Query()), ch.String(), f["SignedHeaders"], payload}, "\n")
	scope := strings.Join(cred[1:], "/")
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canon))
	k := hmacSHA([]byte("AWS4"+c.SecretKey), cred[1])
	k = hmacSHA(k, cred[2])
	k = hmacSHA(k, cred[3])
	k = hmacSHA(k, "aws4_request")
	want := hex.EncodeToString(hmacSHA(k, sts))
	if !hmac.Equal([]byte(want), []byte(f["Signature"])) {
		return errAuth
	}
	return nil
}

func canonicalPath(r *http.Request) string {
	p := r.URL.EscapedPath()
	if p == "" {
		return "/"
	}
	// S3 signs the path as the client encoded it, encoded once.
	dec, err := url.PathUnescape(p)
	if err != nil {
		return p
	}
	return awsEscape(dec, false)
}

func canonicalQuery(q url.Values) string {
	var parts []string
	for k, vs := range q {
		for _, v := range vs {
			parts = append(parts, awsEscape(k, true)+"="+awsEscape(v, true))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "&")
}

func awsEscape(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !slash:
			b.WriteByte(c)
		default:
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}
