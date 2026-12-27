package camera

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

var testConfiguration = []byte{1, 0x42, 0xe0, 0x1f, 0xff, 0xe1, 0, 0}

func testFrames(frames ...frame) []byte {
	body := []byte{}
	for _, one := range frames {
		body = binary.BigEndian.AppendUint64(body, one.at)
		body = append(body, 0)
		if one.key {
			body[len(body)-1] = 1
		}
		body = binary.BigEndian.AppendUint32(body, uint32(len(one.data)))
		body = append(body, one.data...)
	}
	return body
}

func TestFragments(t *testing.T) {
	video := &fragments{}
	_, err := video.start(1280, 720, []byte("<html>"))
	assert.NotNil(t, err)
	start, err := video.start(1280, 720, testConfiguration)
	assert.Nil(t, err)
	assert.Contains(t, string(start), "avcC"+string(testConfiguration))
	assert.Nil(t, video.add([]frame{{at: 5000, key: true, data: []byte("one")}}), "how long it lasts is not known yet")
	piece := video.add([]frame{{at: 38000, data: []byte("two")}, {at: 38000, data: []byte("again")},
		{at: 71000, data: []byte("three")}})
	assert.Contains(t, string(piece), "mdatonetwo")
	assert.Contains(t, string(piece), string(numbers(33000, 3, 0x2000000, 33000, 3, 0x1010000)))
	size := binary.BigEndian.Uint32(piece)
	assert.Equal(t, "moof", string(piece[4:8]))
	assert.Contains(t, string(piece), string(numbers(0x701, 2, size+8)), "the data begins right after the mdat's head")
	piece = video.add([]frame{{at: 104000, data: []byte("four")}})
	assert.Contains(t, string(piece), "tfdt"+string(numbers(1<<24, 0, 66000)), "it goes on where the last piece ended")

	// It passes through what cuts the other cameras' videos.
	stream := newVideoStream()
	pieces := stream.watch()
	assert.Nil(t, stream.readFrom(bytes.NewReader(append(start, piece...))))
	assert.Equal(t, start, <-pieces)
	assert.Equal(t, piece, <-pieces)
}

func states(receiver *Receiver) string {
	result := []string{}
	for _, one := range receiver.status().Cameras {
		result = append(result, one.Name+" "+one.State)
	}
	return strings.Join(result, ", ")
}

func TestPhone(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	setUpBefore(receiver, "field-pc")
	phones := &Phones{receiver: receiver, key: "secret", videos: map[string]*phoneVideo{}}
	key := "secret"
	post := func(from, path, contentType string, body []byte) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", path, bytes.NewReader(body))
		request.RemoteAddr = from + ":5000"
		request.Header.Set("X-Galaxia-Key", key)
		request.Header.Set("Content-Type", contentType)
		recorder := httptest.NewRecorder()
		phones.ServeHTTP(recorder, request)
		return recorder
	}
	name := func(from, wanted string) *httptest.ResponseRecorder { return post(from, "/name?name="+wanted, "", nil) }

	key = "guess"
	assert.Equal(t, http.StatusForbidden, name("10.0.100.70", "").Code)
	key = "secret"
	assert.Equal(t, http.StatusForbidden, name("8.8.8.8", "").Code)
	assert.Equal(t, "phone-1", name("10.0.100.70", "").Body.String())
	assert.Equal(t, "phone-2", name("10.0.100.71", "").Body.String())
	assert.Equal(t, "phone-1", name("10.0.100.70", "phone-1").Body.String())

	request(receiver, "POST", "/picture?name=field-pc", "10.0.100.5", "x", testPicture(t, 320))
	assert.Equal(t, http.StatusConflict, name("10.0.100.70", "field-pc").Code, "not over a real camera")
	assert.Equal(t, http.StatusConflict,
		post("10.0.100.70", "/picture?name=field-pc", "image/jpeg", testPicture(t, 320)).Code)

	assert.Equal(t, http.StatusNoContent,
		post("10.0.100.70", "/picture?name=phone-1", "image/jpeg", testPicture(t, 320)).Code)
	assert.Equal(t, http.StatusConflict, name("10.0.100.71", "phone-1").Code)
	assert.Contains(t, states(receiver), "phone-1 live")
	assert.Equal(t, http.StatusConflict, post("10.0.100.70", "/frames?name=phone-1&video=a", "", nil).Code)
	assert.Equal(t, http.StatusNoContent,
		post("10.0.100.70", "/start?name=phone-1&video=a&width=1280&height=720", "", testConfiguration).Code)
	receiver.mutex.Lock()
	pieces := receiver.feeds["phone-1"].video.watch()
	receiver.mutex.Unlock()
	assert.Equal(t, http.StatusNoContent, post("10.0.100.70", "/frames?name=phone-1&video=a", "", testFrames(
		frame{at: 1, key: true, data: []byte("one")}, frame{at: 33001, data: []byte("two")})).Code)
	assert.Contains(t, string(<-pieces)+string(<-pieces), "mdatone")
	assert.Equal(t, http.StatusBadRequest, post("10.0.100.70", "/frames?name=phone-1&video=a", "", []byte("short")).Code)
	long := testFrames(frame{at: 70000, data: []byte("x")})
	binary.BigEndian.PutUint32(long[9:], 0xffffffff)
	assert.Equal(t, http.StatusBadRequest, post("10.0.100.70", "/frames?name=phone-1&video=a", "", long).Code)

	assert.Equal(t, http.StatusNoContent, post("10.0.100.70", "/stop?name=phone-1", "", nil).Code)
	_, open := <-pieces
	assert.False(t, open)
	assert.Nil(t, receiver.feeds["phone-1"], "gone, not missing")
}

func TestPhonePagesAreOnlyForThisComputer(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.phones = &Phones{port: PhonePort, key: "secret"}
	receiver.Viewers, _ = ParseViewers("10.0.100.0/24")
	for _, path := range []string{"/phone", "/phone.json"} {
		assert.Equal(t, http.StatusOK, request(receiver, "GET", path, "127.0.0.1", "localhost:8791", nil).Code)
		assert.Equal(t, http.StatusForbidden, request(receiver, "GET", path, "10.0.100.5", "10.0.100.20:8791", nil).Code)
	}
}

func TestCertificateIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.pem")
	first, err := keptCertificate(path)
	assert.Nil(t, err)
	second, err := keptCertificate(path)
	assert.Nil(t, err)
	assert.Equal(t, first.Certificate, second.Certificate, "a phone would have to accept a new one")
	assert.Nil(t, os.WriteFile(path, []byte("cut off by a power cut"), 0o600))
	third, err := keptCertificate(path)
	assert.Nil(t, err)
	assert.NotEqual(t, first.Certificate, third.Certificate)
}
