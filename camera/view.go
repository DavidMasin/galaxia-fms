package camera

import (
	"embed"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/look"
	"github.com/gorilla/websocket"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// What the page shows beside the live video. ServeHTTP lets only this computer and the listed viewers get here.
//
//	/                          the page: cameras, live map, the follow program, looking back
//	/view/<name>, /view/all   one camera, or all of them, and nothing else: for OBS (also as /watch/)
//	/static/                   the pages' scripts and styles
//	/live/<name>               its video over a WebSocket
//	/history.json, /history/   the pictures of the last two minutes
//	/right-place/<name>        the small picture of what a camera should see
//	/field3d                   the field in 3D, see tracker.go
//	/follow/                   the follow program on this computer (field-devices/follow)

// DefaultFollowAddress is where the follow program answers on this computer.
const DefaultFollowAddress = "127.0.0.1:8794"

//go:embed static
var staticFiles embed.FS

var historyName = regexp.MustCompile(`^\d{6}\.\d{3}\.jpg$`)

var staticTypes = map[string]string{
	".js":  "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8",
	".svg": "image/svg+xml",
}

// It answers late when it is busy finding people, and its Stop must not be given up on early.
var followClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}

// serveView answers the page's requests, and says whether this was one.
func (receiver *Receiver) serveView(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	// Viewers get the live pictures, but not where people are, what was, or the robot.
	inField3d := path == "/field3d" || strings.HasPrefix(path, "/field3d/")
	if inField3d || strings.HasPrefix(path, "/follow/") || strings.HasPrefix(path, "/history") ||
		strings.HasPrefix(path, "/right-place/") {
		if address, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !address.Addr().Unmap().IsLoopback() {
			http.Error(w, "only on the computer that receives the cameras", http.StatusForbidden)
			return true
		}
	}
	if strings.HasPrefix(path, "/follow/") {
		receiver.askFollow(w, r, strings.TrimPrefix(path, "/follow"))
		return true
	}
	if inField3d && receiver.Tracker != nil {
		receiver.Tracker.serve(w, r)
		return true
	}
	if r.Method != http.MethodGet {
		return false
	}
	switch {
	case path == "/history.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(receiver.historyList())
	case strings.HasPrefix(path, "/history/"):
		receiver.showHistory(w, r, strings.TrimPrefix(path, "/history/"))
	case strings.HasPrefix(path, "/right-place/"):
		receiver.showRightPlace(w, r, strings.TrimPrefix(path, "/right-place/"))
	case strings.HasPrefix(path, "/live/"):
		receiver.liveVideo(w, r, strings.TrimPrefix(path, "/live/"))
	case strings.HasPrefix(path, "/view/"), strings.HasPrefix(path, "/watch/"):
		data, _ := staticFiles.ReadFile("static/view.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	case strings.HasPrefix(path, "/static/"):
		if look.Serve(w, strings.TrimPrefix(path, "/static/")) {
			return true
		}
		kind := staticTypes[filepath.Ext(path)]
		data, err := staticFiles.ReadFile(path[1:])
		if kind == "" || err != nil {
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(data)
	default:
		return false
	}
	return true
}

var upgrader = websocket.Upgrader{WriteBufferSize: 1 << 16, HandshakeTimeout: 5 * time.Second}

// liveVideo sends the same pieces as showVideo. A browser opens only six ordinary requests to one address at a time, so
// with six cameras over those nothing else on the page would load; WebSockets are counted apart.
func (receiver *Receiver) liveVideo(w http.ResponseWriter, r *http.Request, name string) {
	stream := receiver.videoOf(name)
	if stream == nil {
		http.Error(w, "no video from this camera", http.StatusNotFound)
		return
	}
	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // It has answered already.
	}
	defer connection.Close()
	pieces := stream.watch()
	defer stream.leave(pieces)
	go func() {
		// The page sends nothing; this only notices that it has gone.
		connection.SetReadLimit(1024)
		for {
			if _, _, err := connection.NextReader(); err != nil {
				stream.leave(pieces)
				return
			}
		}
	}()
	checked := time.Now()
	for piece := range pieces {
		if time.Since(checked) > 2*time.Second {
			// Somebody who was taken off the list stops seeing, also in a page that is open.
			address, err := netip.ParseAddrPort(r.RemoteAddr)
			host, _, _ := net.SplitHostPort(r.Host)
			if err != nil || !receiver.mayLook(address.Addr().Unmap(), host, r.URL.Path) {
				return
			}
			checked = time.Now()
		}
		_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := connection.WriteMessage(websocket.BinaryMessage, piece); err != nil {
			return
		}
	}
}

func (receiver *Receiver) videoOf(name string) *videoStream {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	if feed := receiver.feeds[name]; feed != nil {
		return feed.video
	}
	return nil
}

type pastPicture struct {
	File string `json:"file"`
	At   int64  `json:"at"` // Milliseconds since 1970.
}

// historyList gives each camera's kept pictures, oldest first.
func (receiver *Receiver) historyList() map[string][]pastPicture {
	result := map[string][]pastPicture{}
	folders, _ := os.ReadDir(filepath.Join(receiver.folder, "history"))
	for _, folder := range folders {
		name, isCamera := strings.CutPrefix(folder.Name(), "camera-")
		if !isCamera || !ValidName(name) {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(receiver.folder, "history", folder.Name()))
		pictures := []pastPicture{}
		for _, file := range files {
			// One that was deleted since the folder was read gives an error here.
			if info, err := file.Info(); err == nil && historyName.MatchString(file.Name()) {
				pictures = append(pictures, pastPicture{file.Name(), info.ModTime().UnixMilli()})
			}
		}
		if len(pictures) > 0 {
			result[name] = pictures
		}
	}
	return result
}

func (receiver *Receiver) showHistory(w http.ResponseWriter, r *http.Request, path string) {
	name, file, _ := strings.Cut(path, "/")
	if !ValidName(name) || !historyName.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	// Read whole at once: Windows does not let the receiver delete a file while it is open.
	picture, err := os.ReadFile(filepath.Join(receiver.folder, "history", "camera-"+name, file))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(picture)
}

// showRightPlace gives what the camera saw when its place was right, so that a person can compare.
func (receiver *Receiver) showRightPlace(w http.ResponseWriter, r *http.Request, name string) {
	if !ValidName(name) {
		http.NotFound(w, r)
		return
	}
	paths := receiver.scenePaths(name)
	if len(paths) == 0 {
		http.NotFound(w, r)
		return
	}
	picture, err := os.ReadFile(paths[len(paths)-1]) // The newest: its light is the likeliest.
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(picture)
}

// askFollow passes a request on to the follow program, so that the page can show both. Only what the page needs.
func (receiver *Receiver) askFollow(w http.ResponseWriter, r *http.Request, path string) {
	get := r.Method == http.MethodGet &&
		(path == "/status.json" || path == "/field-map.json" || strings.HasPrefix(path, "/picture/"))
	if !get && !(r.Method == http.MethodPost && path == "/act") {
		http.NotFound(w, r)
		return
	}
	// A browser says which page an order comes from. Only this one's may steer a robot.
	if !get && r.Header.Get("Origin") != "http://"+r.Host {
		http.Error(w, "only from the cameras page", http.StatusForbidden)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method, "http://"+receiver.followAddress+path,
		http.MaxBytesReader(w, r.Body, 1<<16))
	if err != nil {
		http.Error(w, "not a request it can take", http.StatusBadRequest)
		return
	}
	// It takes orders only as JSON, which another site's page cannot send without asking first.
	request.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	request.ContentLength = r.ContentLength
	response, err := followClient.Do(request)
	if err != nil {
		http.Error(w, "the follow program does not answer", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	w.WriteHeader(response.StatusCode)
	if _, err := io.Copy(w, response.Body); err != nil && r.Context().Err() == nil {
		log.Printf("The follow program's answer broke off: %v", err)
	}
}
