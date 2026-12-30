package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	signTime     = "20060102T150405Z"
	emptyPayload = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// sign adds AWS's Signature Version 4 to a request, which every S3 server understands. The secret itself is never sent.
// The request's URL must have been made with escape and encodeQuery, as both sides compute the signature from them.
func sign(request *http.Request, credentials Credentials, region, payloadHash string, now time.Time) {
	now = now.UTC()
	request.Header.Set("X-Amz-Date", now.Format(signTime))
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)

	values := map[string]string{"host": request.URL.Host}
	for name, value := range request.Header {
		name = strings.ToLower(name)
		if strings.HasPrefix(name, "x-amz-") || name == "content-md5" || name == "content-type" || name == "range" {
			values[name] = strings.Join(strings.Fields(strings.Join(value, ",")), " ")
		}
	}
	var names []string
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + values[name] + "\n")
	}
	signed := strings.Join(names, ";")

	canonical := strings.Join([]string{request.Method, request.URL.EscapedPath(), request.URL.RawQuery,
		headers.String(), signed, payloadHash}, "\n")
	hash := sha256.Sum256([]byte(canonical))
	scope := now.Format("20060102") + "/" + region + "/s3/aws4_request"
	text := "AWS4-HMAC-SHA256\n" + now.Format(signTime) + "\n" + scope + "\n" + hex.EncodeToString(hash[:])

	key := []byte("AWS4" + credentials.SecretAccessKey)
	for _, part := range strings.Split(scope, "/") {
		key = hmacSum(key, part)
	}
	request.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+credentials.AccessKeyID+"/"+scope+
		",SignedHeaders="+signed+",Signature="+hex.EncodeToString(hmacSum(key, text)))
}

func hmacSum(key []byte, text string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}

// escape writes a path or a value as the signature wants it: all but letters, digits and -._~ in percent form. Go's own
// functions leave other characters alone.
func escape(text string, keepSlash bool) string {
	const digits = "0123456789ABCDEF"
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0 ||
			c == '/' && keepSlash {
			out.WriteByte(c)
		} else {
			out.WriteByte('%')
			out.WriteByte(digits[c>>4])
			out.WriteByte(digits[c&15])
		}
	}
	return out.String()
}

func encodeQuery(query url.Values) string {
	var pairs []string
	for name, values := range query {
		for _, value := range values {
			pairs = append(pairs, escape(name, false)+"="+escape(value, false))
		}
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "&")
}
