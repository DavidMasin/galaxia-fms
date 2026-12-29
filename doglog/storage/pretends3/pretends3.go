// Package pretends3 is a bucket that is not there: enough of an S3 server, in memory, to try uploads against. It checks
// signatures with its own code and is as strict as Cloudflare R2 where uploads can go wrong.
package pretends3

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Object is a file in the bucket.
type Object struct {
	Data     []byte
	ETag     string
	Modified time.Time
	Header   http.Header // Its Content-Type and x-amz-meta-*
}

// Fault is what goes wrong with a request. The zero value is nothing.
type Fault struct {
	Status int    // Answer this, such as 503,
	Code   string // with this in the XML,
	After  bool   // but do what was asked first, as when an answer is lost.
	Cut    int64  // Read so many bytes of the request, then close the connection.
}

// Server is the bucket. It is an http.Handler. Set its fields before its first request.
type Server struct {
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	MinPart         int64                         // The smallest part but for the last; 5 MB as everywhere.
	PageSize        int                           // How many entries a list gives at once; 1000.
	OtherSums       bool                          // Checksums are not made of MD5, as on some servers.
	Now             func() time.Time              // The server's clock
	Fail            func(r *http.Request) Fault   // Asked for every request with a good signature.
	Seen            func(method, resource string) // Told of every request: the path and the query, with no signature.

	mutex   sync.Mutex
	objects map[string]*Object
	uploads map[string]*upload
}

type upload struct {
	key    string
	header http.Header
	begun  time.Time
	parts  map[int]*Object
}

// New makes an empty bucket that one key opens.
func New(bucket, accessKeyID, secretAccessKey string) *Server {
	return &Server{Bucket: bucket, AccessKeyID: accessKeyID, SecretAccessKey: secretAccessKey, MinPart: 5 << 20,
		PageSize: 1000, Now: time.Now, objects: map[string]*Object{}, uploads: map[string]*upload{}}
}

// Set puts a file there as another program would, such as Studio its key.
func (server *Server) Set(key string, data []byte) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.objects[key] = server.object(data, http.Header{})
}

// Get returns a file, or nil.
func (server *Server) Get(key string) *Object {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return server.objects[key]
}

// Delete removes a file as another program would.
func (server *Server) Delete(key string) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	delete(server.objects, key)
}

// Objects returns the names of all files, in order.
func (server *Server) Objects() []string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	keys := []string{}
	for key := range server.objects {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Unfinished returns the names of the files of which parts lie there, for which a real bucket asks money.
func (server *Server) Unfinished() []string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	keys := []string{}
	for _, upload := range server.uploads {
		keys = append(keys, upload.key)
	}
	sort.Strings(keys)
	return keys
}

// ForgetUploads throws unfinished uploads away, as a real bucket does after a week.
func (server *Server) ForgetUploads() {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.uploads = map[string]*upload{}
}

func (server *Server) object(data []byte, header http.Header) *Object {
	tag := fmt.Sprintf("%x", md5.Sum(data))
	if server.OtherSums {
		tag = fmt.Sprintf("%x", sha256.Sum256(data))[:32]
	}
	return &Object{Data: data, ETag: tag, Modified: server.Now().UTC().Truncate(time.Second), Header: header}
}

func (server *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Date", server.Now().UTC().Format(http.TimeFormat))
	if server.Seen != nil {
		server.Seen(r.Method, r.URL.RequestURI())
	}
	if status, code := server.signature(r); code != "" {
		refuse(w, r, status, code)
		return
	}
	var fault Fault
	if server.Fail != nil {
		fault = server.Fail(r)
	}
	if fault.Cut > 0 {
		_, _ = io.CopyN(io.Discard, r.Body, fault.Cut)
		panic(http.ErrAbortHandler)
	}
	if fault.Status != 0 && !fault.After {
		refuse(w, r, fault.Status, fault.Code)
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != r.Header.Get("X-Amz-Content-Sha256") {
		refuse(w, r, 400, "XAmzContentSHA256Mismatch")
		return
	}
	if sum := r.Header.Get("Content-Md5"); sum != "" {
		if real := md5.Sum(data); base64.StdEncoding.EncodeToString(real[:]) != sum {
			refuse(w, r, 400, "BadDigest")
			return
		}
	}
	if fault.Status != 0 {
		server.answer(&lost{header: http.Header{}}, r, data)
		refuse(w, r, fault.Status, fault.Code)
		return
	}
	server.answer(w, r, data)
}

// lost is an answer that nobody gets.
type lost struct{ header http.Header }

func (lost *lost) Header() http.Header            { return lost.header }
func (lost *lost) Write(data []byte) (int, error) { return len(data), nil }
func (lost *lost) WriteHeader(int)                {}

func (server *Server) answer(w http.ResponseWriter, r *http.Request, data []byte) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if bucket != server.Bucket {
		refuse(w, r, 404, "NoSuchBucket")
		return
	}
	query := r.URL.Query()
	id := query.Get("uploadId")
	var open *upload
	if id != "" {
		if open = server.uploads[id]; open == nil || open.key != key {
			refuse(w, r, 404, "NoSuchUpload")
			return
		}
	}
	switch {
	case key == "" && r.Method == http.MethodGet && query.Has("uploads"):
		server.listUploads(w, query)
	case key == "" && r.Method == http.MethodGet && query.Get("list-type") == "2":
		server.list(w, query)
	case key == "":
		refuse(w, r, 501, "NotImplemented")
	case r.Method == http.MethodPost && query.Has("uploads"):
		id = random()
		server.uploads[id] = &upload{key, kept(r.Header), server.Now(), map[int]*Object{}}
		answerXML(w, struct {
			XMLName               xml.Name `xml:"InitiateMultipartUploadResult"`
			Bucket, Key, UploadId string
		}{Bucket: bucket, Key: key, UploadId: id})
	case r.Method == http.MethodPut && open != nil:
		number, err := strconv.Atoi(query.Get("partNumber"))
		if err != nil || number < 1 || number > 10000 {
			refuse(w, r, 400, "InvalidArgument")
			return
		}
		open.parts[number] = server.object(data, nil)
		w.Header().Set("ETag", `"`+open.parts[number].ETag+`"`)
	case r.Method == http.MethodGet && open != nil:
		server.listParts(w, open, query)
	case r.Method == http.MethodDelete && open != nil:
		delete(server.uploads, id)
		w.WriteHeader(204)
	case r.Method == http.MethodPost && open != nil:
		if code := server.complete(open, data); code != "" {
			refuse(w, r, 400, code)
			return
		}
		delete(server.uploads, id)
		answerXML(w, struct {
			XMLName           xml.Name `xml:"CompleteMultipartUploadResult"`
			Bucket, Key, ETag string
		}{Bucket: bucket, Key: key, ETag: `"` + server.objects[key].ETag + `"`})
	case r.Method == http.MethodPut:
		server.objects[key] = server.object(data, kept(r.Header))
		w.Header().Set("ETag", `"`+server.objects[key].ETag+`"`)
	case r.Method == http.MethodDelete:
		delete(server.objects, key)
		w.WriteHeader(204)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		object := server.objects[key]
		if object == nil {
			refuse(w, r, 404, "NoSuchKey")
			return
		}
		for name, values := range object.Header {
			w.Header()[name] = values
		}
		w.Header().Set("ETag", `"`+object.ETag+`"`)
		http.ServeContent(w, r, "", object.Modified, bytes.NewReader(object.Data))
	default:
		refuse(w, r, 501, "NotImplemented")
	}
}

func (server *Server) complete(open *upload, data []byte) string {
	var asked struct {
		Parts []struct {
			PartNumber int
			ETag       string
		} `xml:"Part"`
	}
	if xml.Unmarshal(data, &asked) != nil || len(asked.Parts) == 0 {
		return "MalformedXML"
	}
	var whole, sums []byte
	for i, one := range asked.Parts {
		part := open.parts[one.PartNumber]
		if part == nil || strings.Trim(one.ETag, `"`) != part.ETag {
			return "InvalidPart"
		}
		if i > 0 && one.PartNumber <= asked.Parts[i-1].PartNumber {
			return "InvalidPartOrder"
		}
		if last := i == len(asked.Parts)-1; !last && int64(len(part.Data)) < server.MinPart {
			return "EntityTooSmall"
		} else if !last && len(part.Data) != len(open.parts[asked.Parts[0].PartNumber].Data) {
			return "InvalidPart" // R2 wants all of one size.
		}
		whole = append(whole, part.Data...)
		sum, _ := hex.DecodeString(part.ETag)
		sums = append(sums, sum...)
	}
	object := server.object(whole, open.header)
	if !server.OtherSums {
		object.ETag = fmt.Sprintf("%x-%d", md5.Sum(sums), len(asked.Parts))
	}
	server.objects[open.key] = object
	return ""
}

func (server *Server) list(w http.ResponseWriter, query url.Values) {
	type entry struct {
		Key          string
		LastModified string
		ETag         string
		Size         int
	}
	answer := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		EncodingType          string   `xml:",omitempty"`
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		Contents              []entry
	}{EncodingType: query.Get("encoding-type")}
	keys := []string{}
	for key := range server.objects {
		if strings.HasPrefix(key, query.Get("prefix")) && key > query.Get("continuation-token") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	if len(keys) > server.PageSize {
		keys = keys[:server.PageSize]
		answer.IsTruncated, answer.NextContinuationToken = true, keys[len(keys)-1]
	}
	for _, key := range keys {
		object := server.objects[key]
		if answer.EncodingType == "url" {
			key = url.QueryEscape(key)
		}
		answer.Contents = append(answer.Contents, entry{key, object.Modified.Format("2006-01-02T15:04:05.000Z"),
			`"` + object.ETag + `"`, len(object.Data)})
	}
	answerXML(w, answer)
}

func (server *Server) listUploads(w http.ResponseWriter, query url.Values) {
	type entry struct{ Key, UploadId, Initiated string }
	answer := struct {
		XMLName            xml.Name `xml:"ListMultipartUploadsResult"`
		IsTruncated        bool
		NextKeyMarker      string  `xml:",omitempty"`
		NextUploadIdMarker string  `xml:",omitempty"`
		Upload             []entry `xml:"Upload"`
	}{}
	after := query.Get("key-marker") + "\x00" + query.Get("upload-id-marker")
	for id, upload := range server.uploads {
		if strings.HasPrefix(upload.key, query.Get("prefix")) && (after == "\x00" || upload.key+"\x00"+id > after) {
			answer.Upload = append(answer.Upload, entry{upload.key, id, upload.begun.UTC().Format(time.RFC3339)})
		}
	}
	sort.Slice(answer.Upload, func(i, j int) bool {
		a, b := answer.Upload[i], answer.Upload[j]
		return a.Key+"\x00"+a.UploadId < b.Key+"\x00"+b.UploadId
	})
	if len(answer.Upload) > server.PageSize {
		answer.Upload = answer.Upload[:server.PageSize]
		last := answer.Upload[server.PageSize-1]
		answer.IsTruncated, answer.NextKeyMarker, answer.NextUploadIdMarker = true, last.Key, last.UploadId
	}
	answerXML(w, answer)
}

func (server *Server) listParts(w http.ResponseWriter, open *upload, query url.Values) {
	type entry struct {
		PartNumber int
		ETag       string
		Size       int
	}
	answer := struct {
		XMLName              xml.Name `xml:"ListPartsResult"`
		IsTruncated          bool
		NextPartNumberMarker int     `xml:",omitempty"`
		Part                 []entry `xml:"Part"`
	}{}
	after, _ := strconv.Atoi(query.Get("part-number-marker"))
	for number, part := range open.parts {
		if number > after {
			answer.Part = append(answer.Part, entry{number, `"` + part.ETag + `"`, len(part.Data)})
		}
	}
	sort.Slice(answer.Part, func(i, j int) bool { return answer.Part[i].PartNumber < answer.Part[j].PartNumber })
	if len(answer.Part) > server.PageSize {
		answer.Part = answer.Part[:server.PageSize]
		answer.IsTruncated, answer.NextPartNumberMarker = true, answer.Part[server.PageSize-1].PartNumber
	}
	answerXML(w, answer)
}

// kept returns the headers that stay with a file.
func kept(header http.Header) http.Header {
	keep := http.Header{}
	for name, values := range header {
		if name == "Content-Type" || strings.HasPrefix(name, "X-Amz-Meta-") {
			keep[name] = values
		}
	}
	return keep
}

func random() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return hex.EncodeToString(id)
}

func answerXML(w http.ResponseWriter, answer any) {
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(answer)
}

func refuse(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		// A real server repeats the key's name in its message, which must not get into a log.
		_, _ = fmt.Fprintf(w, "%s<Error><Code>%s</Code><Message>pretended, for %s</Message></Error>", xml.Header, code,
			strings.ReplaceAll(url.QueryEscape(r.Header.Get("Authorization")), "+", " "))
	}
}

// signature checks AWS's Signature Version 4, as described in AWS's documentation and not as our client does it.
func (server *Server) signature(r *http.Request) (int, string) {
	fields := map[string]string{}
	rest, ok := strings.CutPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ")
	if !ok {
		return 403, "AccessDenied"
	}
	for _, field := range strings.Split(rest, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(field), "=")
		fields[name] = value
	}
	scope := strings.Split(fields["Credential"], "/")
	if len(scope) != 5 || scope[0] != server.AccessKeyID {
		return 403, "InvalidAccessKeyId"
	}
	date := r.Header.Get("X-Amz-Date")
	at, err := time.Parse("20060102T150405Z", date)
	if err != nil || server.Now().Sub(at).Abs() > 15*time.Minute {
		return 403, "RequestTimeTooSkewed"
	}
	canonical := r.Method + "\n" + r.URL.EscapedPath() + "\n" + r.URL.RawQuery + "\n"
	signed := strings.Split(fields["SignedHeaders"], ";")
	for name := range r.Header {
		name = strings.ToLower(name)
		if strings.HasPrefix(name, "x-amz-") && !contains(signed, name) {
			return 403, "AccessDenied"
		}
	}
	for _, name := range signed {
		value := strings.Join(r.Header.Values(name), ",")
		if name == "host" {
			value = r.Host
		}
		canonical += name + ":" + strings.TrimSpace(value) + "\n"
	}
	canonical += "\n" + fields["SignedHeaders"] + "\n" + r.Header.Get("X-Amz-Content-Sha256")
	text := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%x", date, strings.Join(scope[1:], "/"), sha256.Sum256([]byte(canonical)))
	key := []byte("AWS4" + server.SecretAccessKey)
	for _, step := range append(scope[1:], text) {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(step))
		key = mac.Sum(nil)
	}
	if !hmac.Equal([]byte(hex.EncodeToString(key)), []byte(fields["Signature"])) {
		return 403, "SignatureDoesNotMatch"
	}
	return 0, ""
}

func contains(list []string, one string) bool {
	for _, item := range list {
		if item == one {
			return true
		}
	}
	return false
}
