package storage

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	r2Host = ".r2.cloudflarestorage.com"
	// These two go with a file that Galaxia puts into a bucket, and stay with it when Studio moves it.
	markHeader   = "X-Amz-Meta-Galaxia"
	sourceHeader = "X-Amz-Meta-Galaxia-Source"
	// stallTime is how long nothing may move on a connection. There is no limit on a whole request, which can rightly
	// take many minutes.
	stallTime = 90 * time.Second
	// skewTime is how wrong this computer's clock may be before the storage's is used. Storages refuse 15 minutes.
	skewTime = 5 * time.Minute
)

type s3 struct {
	address     *url.URL
	region      string
	bucket      string
	root        string
	credentials *Credentials // A pointer, so that printing the whole does not print it.
	pace        func(context.Context, io.Reader) io.Reader
	limiter     *Limit
	client      *http.Client
	skew        atomic.Int64 // How far the storage's clock is ahead of this computer's.
}

func newS3(config Config) (*s3, error) {
	address, err := url.Parse(strings.TrimRight(strings.TrimSpace(config.Endpoint), "/"))
	// The errors do not repeat the address: somebody may have pasted a key into its field.
	if err != nil || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" ||
		address.Path != "" || address.Scheme != "https" && address.Scheme != "http" {
		return nil, errors.New("the storage's address must look like https://something.r2.cloudflarestorage.com, " +
			"without the bucket's name behind it")
	}
	if address.Scheme == "http" && !config.AllowHTTP && !thisComputer(address.Hostname()) {
		return nil, errors.New("the storage's address must begin with https://, or everybody on the way can read the films")
	}
	if config.Bucket == "" || strings.ContainsAny(config.Bucket, "/\\?# ") {
		return nil, errors.New("the name of the bucket is missing, or is not one")
	}
	root := strings.Trim(strings.TrimSpace(config.Root), "/")
	if root != "" {
		if err = checkForeignPath(root); err != nil {
			return nil, err
		}
	}
	credentials := config.Credentials
	if credentials == (Credentials{}) {
		if credentials, err = LoadCredentials(config.Endpoint, config.Bucket); err != nil {
			return nil, err
		}
	}
	region := config.Region
	if region == "" {
		region = "us-east-1" // What servers that have no regions go by.
		if strings.HasSuffix(address.Hostname(), r2Host) {
			region = "auto"
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableCompression = true
	return &s3{address: address, region: region, bucket: config.Bucket, root: root, credentials: &credentials,
		pace: config.Pace, limiter: newLimit(), client: &http.Client{
			Transport: transport,
			// Nothing is sent to an address that David did not enter.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}, nil
}

func thisComputer(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (s3 *s3) name() string {
	host := s3.address.Hostname()
	if strings.HasSuffix(host, r2Host) {
		host = "Cloudflare R2"
	}
	return host + ", bucket " + s3.bucket
}

func (s3 *s3) identity() string {
	return "s3|" + strings.ToLower(s3.address.String()) + "|" + s3.bucket + "|" + s3.root
}

func (s3 *s3) limit() *Limit { return s3.limiter }

func (s3 *s3) key(path string) string {
	if s3.root == "" {
		return path
	}
	return s3.root + "/" + path
}

// call is one request, and its answer when that says it went well. The caller closes the body. An empty key asks for
// the bucket itself.
func (s3 *s3) call(
	ctx context.Context, method, key string, query url.Values, header http.Header, data []byte,
) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	stall := time.AfterFunc(stallTime, func() { cancel(errStalled) })
	body := &sending{stall: stall}
	body.held, _ = ctx.Value(waitingKey{}).(*waiting)
	fail := func(err error) (*http.Response, error) {
		stall.Stop()
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, errStalled) {
			err = cause
		} else {
			err = lineError(err)
		}
		cancel(nil)
		return nil, err
	}
	payload := emptyPayload
	if len(data) > 0 {
		sum := sha256.Sum256(data)
		payload = hex.EncodeToString(sum[:])
		body.from = bytes.NewReader(data)
		if s3.pace != nil {
			body.from = s3.pace(ctx, body.from)
		}
		body.from = s3.limiter.reader(ctx, body.from)
		// The first piece is taken before anything is sent, so that no connection waits while uploads stand still.
		first := make([]byte, min(len(data), 512))
		if _, err := io.ReadFull(body, first); err != nil {
			return fail(err)
		}
		body.from = io.MultiReader(bytes.NewReader(first), body.from)
	}

	address := *s3.address
	address.Path = "/" + s3.bucket
	if key != "" {
		address.Path += "/" + key
	}
	address.RawPath = escape(address.Path, true)
	address.RawQuery = encodeQuery(query)
	request, err := http.NewRequestWithContext(ctx, method, address.String(), nil)
	if err != nil {
		return fail(err)
	}
	// Parsing the address drops the escaped form when it thinks that it says nothing more.
	request.URL.Path, request.URL.RawPath = address.Path, address.RawPath
	if len(data) > 0 {
		request.Body = io.NopCloser(body)
		request.ContentLength = int64(len(data))
	}
	for name, values := range header {
		request.Header[name] = values
	}
	sign(request, *s3.credentials, s3.region, payload, time.Now().Add(time.Duration(s3.skew.Load())))
	response, err := s3.client.Do(request)
	if err != nil {
		return fail(err)
	}
	stall.Reset(stallTime)
	response.Body = &receiving{response.Body, stall, cancel}
	if response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	return nil, s3.refusal(method, key, response)
}

var errStalled = errors.New("nothing moved on the connection to the storage")

// lineError is for what went wrong before an answer came. Go's own error would name the whole address.
func lineError(err error) error {
	var address *url.Error
	if errors.As(err, &address) {
		err = address.Err
	}
	return temporaryError{fmt.Errorf("the storage cannot be reached: %w", err)}
}

// sending is a request's body. While it is held back, on purpose, the watch for a dead connection rests.
type sending struct {
	from  io.Reader
	stall *time.Timer
	held  *waiting
}

func (body *sending) Read(into []byte) (int, error) {
	body.stall.Stop()
	begun := time.Now()
	n, err := body.from.Read(into)
	if body.held != nil {
		body.held.add(time.Since(begun))
	}
	body.stall.Reset(stallTime)
	return n, err
}

// receiving is an answer's body. Between two reads the caller may take as long as it likes.
type receiving struct {
	io.ReadCloser
	stall  *time.Timer
	cancel context.CancelCauseFunc
}

func (body *receiving) Read(into []byte) (int, error) {
	body.stall.Reset(stallTime)
	defer body.stall.Stop()
	return body.ReadCloser.Read(into)
}

func (body *receiving) Close() error {
	body.stall.Stop()
	err := body.ReadCloser.Close()
	body.cancel(nil)
	return err
}

// s3Error is the server's word for what is wrong. Its longer message is not kept, as it can hold the key's name.
type s3Error struct {
	XMLName xml.Name `xml:"Error"`
	Code    string   `xml:"Code"`
	Message string   `xml:"Message"`
}

func (s3 *s3) refusal(method, key string, response *http.Response) error {
	var said s3Error
	data, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	_ = xml.Unmarshal(data, &said)
	status := response.StatusCode
	if status == http.StatusForbidden || said.Code == "RequestTimeTooSkewed" {
		// A field computer without internet for a year has a wrong clock, and every request is refused for it.
		if theirs, err := http.ParseTime(response.Header.Get("Date")); err == nil {
			skew := time.Until(theirs)
			if (skew - time.Duration(s3.skew.Load())).Abs() > skewTime {
				s3.skew.Store(int64(skew))
				return temporaryError{errors.New("this computer's clock differs from the storage's")}
			}
		}
	}
	return s3.meaning(method, key, status, said)
}

func (s3 *s3) meaning(method, key string, status int, said s3Error) error {
	code := said.Code
	// Anything but a plain word is not S3's, and may be a page of some server in between.
	if len(code) > 60 || strings.ContainsFunc(code, func(r rune) bool { return r < '0' || r > 'z' }) {
		code = ""
	}
	what := strings.TrimSpace(code + " " + strconv.Itoa(status))
	switch {
	case code == "NoSuchUpload" || code == "NoSuchKey",
		status == http.StatusNotFound && code == "" && key != "" && (method == http.MethodHead || method == http.MethodGet):
		return ErrNotFound
	case code == "NoSuchBucket":
		return fmt.Errorf("the storage has no bucket called %q", s3.bucket)
	case code == "RequestTimeout" || code == "SlowDown" || code == "InternalError" || code == "BadDigest" ||
		code == "IncompleteBody" || code == "OperationAborted" || code == "XAmzContentSHA256Mismatch" ||
		status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500 && status != 501:
		return temporaryError{fmt.Errorf("the storage cannot do it now (%s)", what)}
	case code == "RequestTimeTooSkewed":
		return errors.New("the storage refused because this computer's clock is wrong: set its date and time")
	case status == http.StatusUnauthorized || status == http.StatusForbidden,
		// Cloudflare says this for an access key of the wrong length.
		code == "InvalidArgument" && strings.Contains(strings.ToLower(said.Message), "access key"):
		return fmt.Errorf("%w (%s)", ErrRefused, what)
	case status < 400:
		return fmt.Errorf("the storage says that the bucket is at another address (%s): check the address and the region", what)
	}
	return fmt.Errorf("the storage refused a request (%s)", what)
}

// callXML is a request whose answer is small. into may be nil.
func (s3 *s3) callXML(
	ctx context.Context, method, key string, query url.Values, header http.Header, data []byte, into any,
) (http.Header, error) {
	response, err := s3.call(ctx, method, key, query, header, data)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, lineError(err)
	}
	// Finishing an upload can begin its answer with 200, and then say that it went wrong.
	var said s3Error
	if xml.Unmarshal(answer, &said) == nil && said.Code != "" {
		return nil, s3.meaning(method, key, http.StatusInternalServerError, said)
	}
	if into != nil {
		if err = xml.Unmarshal(answer, into); err != nil {
			return nil, temporaryError{errors.New("the storage's answer is not one of an S3 server: check the address")}
		}
	}
	return response.Header, nil
}

func tagOf(header string) string {
	return strings.Trim(strings.TrimPrefix(strings.TrimSpace(header), "W/"), `"`)
}

func (s3 *s3) stat(ctx context.Context, path string) (Info, error) {
	response, err := s3.call(ctx, http.MethodHead, s3.key(path), nil, nil, nil)
	if err != nil {
		return Info{}, err
	}
	defer response.Body.Close()
	info := Info{Path: path, Size: response.ContentLength, Checksum: tagOf(response.Header.Get("ETag")),
		Ours: response.Header.Get(markHeader) != "", source: response.Header.Get(sourceHeader)}
	info.Modified, _ = http.ParseTime(response.Header.Get("Last-Modified"))
	return info, nil
}

func (s3 *s3) list(ctx context.Context, folder string) ([]Info, error) {
	rootPrefix := s3.key("")
	prefix := rootPrefix
	if folder != "" {
		prefix += folder + "/"
	}
	var found []Info
	for next := ""; ; {
		// The answer is XML, which cannot hold every character that a name may have.
		query := url.Values{"list-type": {"2"}, "encoding-type": {"url"}}
		if prefix != "" {
			query.Set("prefix", prefix)
		}
		if next != "" {
			query.Set("continuation-token", next)
		}
		var page struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Encoding string   `xml:"EncodingType"`
			More     bool     `xml:"IsTruncated"`
			Next     string   `xml:"NextContinuationToken"`
			Files    []struct {
				Key      string    `xml:"Key"`
				Size     int64     `xml:"Size"`
				ETag     string    `xml:"ETag"`
				Modified time.Time `xml:"LastModified"`
			} `xml:"Contents"`
		}
		err := retry(ctx, func(ctx context.Context) error {
			page.Files, page.More, page.Next = nil, false, ""
			_, err := s3.callXML(ctx, http.MethodGet, "", query, nil, nil, &page)
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, file := range page.Files {
			key := file.Key
			if page.Encoding == "url" {
				if key, err = url.QueryUnescape(key); err != nil {
					continue
				}
			}
			if strings.HasPrefix(key, prefix) && !strings.HasSuffix(key, "/") {
				found = append(found, Info{Path: strings.TrimPrefix(key, rootPrefix), Size: file.Size,
					Modified: file.Modified, Checksum: tagOf(file.ETag)})
			}
		}
		if !page.More {
			return found, nil
		}
		// Half a list would look like files that are gone.
		if page.Next == "" || page.Next == next {
			return nil, errors.New("the storage did not give its whole list of files")
		}
		next = page.Next
	}
}

func (s3 *s3) open(ctx context.Context, path string, offset, length int64) (io.ReadCloser, error) {
	header := http.Header{}
	if length >= 0 {
		header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	}
	response, err := s3.call(ctx, http.MethodGet, s3.key(path), nil, header, nil)
	if err != nil {
		return nil, err
	}
	if length >= 0 && response.StatusCode != http.StatusPartialContent && (offset > 0 || response.ContentLength > length) {
		_ = response.Body.Close()
		return nil, errors.New("the storage cannot give a part of a file")
	}
	return struct {
		io.Reader
		io.Closer
	}{s3.limiter.reader(ctx, response.Body), response.Body}, nil
}

func (s3 *s3) remove(ctx context.Context, path string) error {
	_, err := s3.callXML(ctx, http.MethodDelete, s3.key(path), nil, nil, nil, nil)
	return err
}

func marks(path, source string) http.Header {
	return http.Header{"Content-Type": {contentType(path)}, markHeader: {"1"}, sourceHeader: {source}}
}

// withSum makes the storage check what arrives, whatever it says of the signature's own checksum.
func withSum(header http.Header, data []byte) http.Header {
	sum := md5.Sum(data)
	header.Set("Content-Md5", base64.StdEncoding.EncodeToString(sum[:]))
	return header
}

func (s3 *s3) put(ctx context.Context, path string, data []byte, source string) error {
	_, err := s3.callXML(ctx, http.MethodPut, s3.key(path), nil, withSum(marks(path, source), data), data, nil)
	return err
}

func (s3 *s3) start(ctx context.Context, path, source string) (string, error) {
	var answer struct {
		XMLName xml.Name `xml:"InitiateMultipartUploadResult"`
		ID      string   `xml:"UploadId"`
	}
	_, err := s3.callXML(ctx, http.MethodPost, s3.key(path), url.Values{"uploads": {""}}, marks(path, source), nil, &answer)
	if err == nil && answer.ID == "" {
		err = temporaryError{errors.New("the storage did not begin the upload")}
	}
	return answer.ID, err
}

func (s3 *s3) uploads(ctx context.Context, path string) ([]string, error) {
	key := s3.key(path)
	var ids []string
	keyMarker, idMarker := "", ""
	for {
		query := url.Values{"uploads": {""}, "prefix": {key}}
		if keyMarker != "" {
			query.Set("key-marker", keyMarker)
			query.Set("upload-id-marker", idMarker)
		}
		var page struct {
			XMLName xml.Name `xml:"ListMultipartUploadsResult"`
			More    bool     `xml:"IsTruncated"`
			Key     string   `xml:"NextKeyMarker"`
			ID      string   `xml:"NextUploadIdMarker"`
			Uploads []struct {
				Key string `xml:"Key"`
				ID  string `xml:"UploadId"`
			} `xml:"Upload"`
		}
		if _, err := s3.callXML(ctx, http.MethodGet, "", query, nil, nil, &page); err != nil {
			return nil, err
		}
		for _, upload := range page.Uploads {
			if upload.Key == key {
				ids = append(ids, upload.ID)
			}
		}
		if !page.More {
			return ids, nil
		}
		if page.Key == "" || page.Key == keyMarker && page.ID == idMarker {
			return nil, errors.New("the storage did not give its whole list of unfinished uploads")
		}
		keyMarker, idMarker = page.Key, page.ID
	}
}

func (s3 *s3) part(
	ctx context.Context, path, id string, number int, offset int64, data []byte,
) (string, error) {
	query := url.Values{"partNumber": {strconv.Itoa(number)}, "uploadId": {id}}
	header, err := s3.callXML(ctx, http.MethodPut, s3.key(path), query, withSum(http.Header{}, data), data, nil)
	if err != nil {
		return "", err
	}
	tag := tagOf(header.Get("ETag"))
	if tag == "" {
		return "", errors.New("the storage did not name the part it received")
	}
	return tag, nil
}

func (s3 *s3) parts(ctx context.Context, path, id string, partSize int64) (map[int]string, error) {
	tags := map[int]string{}
	for marker := ""; ; {
		query := url.Values{"uploadId": {id}}
		if marker != "" {
			query.Set("part-number-marker", marker)
		}
		var page struct {
			XMLName xml.Name `xml:"ListPartsResult"`
			More    bool     `xml:"IsTruncated"`
			Next    string   `xml:"NextPartNumberMarker"`
			Parts   []struct {
				Number int    `xml:"PartNumber"`
				ETag   string `xml:"ETag"`
			} `xml:"Part"`
		}
		if _, err := s3.callXML(ctx, http.MethodGet, s3.key(path), query, nil, nil, &page); err != nil {
			return nil, err
		}
		for _, part := range page.Parts {
			tags[part.Number] = tagOf(part.ETag)
		}
		if !page.More || page.Next == "" || page.Next == marker {
			return tags, nil
		}
		marker = page.Next
	}
}

func (s3 *s3) finish(ctx context.Context, path, id string, partSize int64, tags []string) error {
	type xmlPart struct {
		Number int    `xml:"PartNumber"`
		ETag   string `xml:"ETag"`
	}
	list := struct {
		XMLName xml.Name  `xml:"CompleteMultipartUpload"`
		Parts   []xmlPart `xml:"Part"`
	}{}
	for i, tag := range tags {
		list.Parts = append(list.Parts, xmlPart{i + 1, `"` + tag + `"`})
	}
	data, err := xml.Marshal(list)
	if err != nil {
		return err
	}
	header := http.Header{"Content-Type": {"application/xml"}}
	_, err = s3.callXML(ctx, http.MethodPost, s3.key(path), url.Values{"uploadId": {id}}, header, data, nil)
	return err
}

func (s3 *s3) abort(ctx context.Context, path, id string) error {
	_, err := s3.callXML(ctx, http.MethodDelete, s3.key(path), url.Values{"uploadId": {id}}, nil, nil, nil)
	return err
}
