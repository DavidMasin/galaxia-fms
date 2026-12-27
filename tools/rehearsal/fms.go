// The FMS under test: the real program, started in a folder of its own with an empty event, and the requests a phone
// sends it.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/gorilla/websocket"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "embed"
)

//go:embed game.yaml
var gameYaml []byte

// The game the matches are played with, and the same one under another name to change to.
const (
	rehearsalGame = "rehearsal"
	otherGame     = "rehearsal-other"
)

// The ports driver stations use are fixed: with another FMS on this computer there can be no rehearsal.
const (
	driverStationTcpPort = 1750
	driverStationUdpPort = 1160
)

// errPortsTaken says that the rehearsal cannot run here now, which says nothing about the FMS.
var errPortsTaken = errors.New("the driver station ports are in use")

type fms struct {
	binary   string
	folder   string
	httpPort int
	mqttPort int
	process  *exec.Cmd
	exited   chan struct{}
	output   *logBuffer
}

// logBuffer keeps what the FMS writes.
type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(data)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// buildFms builds the program from the repository into the folder.
func buildFms(repository, folder string, race bool) (string, error) {
	binary := filepath.Join(folder, "galaxia-fms-rehearsal.exe")
	arguments := []string{"build", "-o", binary}
	if race {
		arguments = append(arguments, "-race")
	}
	build := exec.Command("go", append(arguments, ".")...)
	build.Dir = repository
	if output, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("the FMS does not build: %v\n%s", err, output)
	}
	return binary, nil
}

// prepareFms makes a folder in which the program finds its pages, the rehearsal's game and an event with matches.
func prepareFms(repository, binary, folder string) (*fms, error) {
	for _, address := range []string{
		fmt.Sprintf(":%d", driverStationTcpPort), fmt.Sprintf("127.0.0.1:%d", driverStationTcpPort),
	} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errPortsTaken, err)
		}
		listener.Close()
	}
	packets, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", driverStationUdpPort))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errPortsTaken, err)
	}
	packets.Close()

	for _, name := range []string{"static", "templates", "schedules"} {
		source, target := filepath.Join(repository, name), filepath.Join(folder, name)
		if os.Symlink(source, target) != nil { // Windows allows links only to some.
			if err := os.CopyFS(target, os.DirFS(source)); err != nil {
				return nil, err
			}
		}
	}
	for _, id := range []string{rehearsalGame, otherGame} {
		game := filepath.Join(folder, "games", id)
		if err := os.MkdirAll(game, 0755); err != nil {
			return nil, err
		}
		definition := bytes.Replace(
			gameYaml, []byte("\nid: rehearsal\nname: Rehearsal\n"), fmt.Appendf(nil, "\nid: %s\nname: %[1]s\n", id), 1,
		)
		if err := os.WriteFile(filepath.Join(game, "game.yaml"), definition, 0644); err != nil {
			return nil, err
		}
	}

	f := &fms{binary: binary, folder: folder, output: new(logBuffer)}
	if f.httpPort, err = freePort(); err != nil {
		return nil, err
	}
	if f.mqttPort, err = freePort(); err != nil {
		return nil, err
	}
	return f, f.makeEvent()
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// Teams of the rehearsal. No real team has these numbers, so a real driver station that happens to reach this FMS is
// told to wait and its robot stays disabled.
var rehearsalTeams = [6]int{9991, 9992, 9993, 9994, 9995, 9996}

const rehearsalMatches = 8

func (f *fms) makeEvent() error {
	db, err := model.OpenDatabase(filepath.Join(f.folder, "event.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	settings, err := db.GetEventSettings()
	if err != nil {
		return err
	}
	settings.Name, settings.GameId, settings.CountdownMode = "Rehearsal", rehearsalGame, model.CountdownGame
	settings.TbaDownloadEnabled = false
	settings.DeviceMqttPort, settings.DeviceMqttWsPort = f.mqttPort, 0
	settings.StartGateEnabled = true
	if err = db.UpdateEventSettings(settings); err != nil {
		return err
	}
	for _, id := range rehearsalTeams {
		if err = db.CreateTeam(&model.Team{Id: id, Nickname: fmt.Sprintf("Pretend %d", id)}); err != nil {
			return err
		}
	}
	t := rehearsalTeams
	for i := 1; i <= rehearsalMatches; i++ {
		if err = db.CreateMatch(&model.Match{
			Type: model.Qualification, TypeOrder: i, Time: time.Now(), ShortName: fmt.Sprintf("Q%d", i),
			LongName: fmt.Sprintf("Qualification %d", i),
			Red1:     t[0], Red2: t[1], Red3: t[2], Blue1: t[3], Blue2: t[4], Blue3: t[5],
		}); err != nil {
			return err
		}
	}
	return nil
}

// start runs the program and waits until it answers.
func (f *fms) start() error {
	f.process = exec.Command(
		f.binary, "-dev", "-no-window", "-port", fmt.Sprint(f.httpPort), "-db", filepath.Join(f.folder, "event.db"),
	)
	f.process.Dir = f.folder
	f.process.Stdout, f.process.Stderr = f.output, f.output
	if err := f.process.Start(); err != nil {
		return err
	}
	exited, process := make(chan struct{}), f.process
	f.exited = exited
	go func() {
		_ = process.Wait()
		close(exited)
	}()
	return within(20*time.Second, func() error {
		select {
		case <-exited:
			return fatal{fmt.Errorf("the FMS ended by itself:\n%s", f.output)}
		default:
		}
		_, err := (&phone{fms: f}).get("/api/v1/health")
		return err
	})
}

// kill ends the program at once, as a power cut does.
func (f *fms) kill() {
	if f.process != nil && f.process.Process != nil {
		_ = f.process.Process.Kill()
		<-f.exited
	}
}

func (f *fms) address() string { return fmt.Sprintf("127.0.0.1:%d", f.httpPort) }

// phone is somebody who uses the app's API, signed in once it has a token.
type phone struct {
	fms   *fms
	who   string
	token string
}

type object = map[string]any

// refused is an answer of the FMS that says no.
type refused struct {
	status  int
	message string
}

func (r *refused) Error() string { return fmt.Sprintf("%d: %s", r.status, r.message) }

var client = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (p *phone) get(path string) (object, error)            { return p.send("GET", path, nil) }
func (p *phone) post(path string, body any) (object, error) { return p.send("POST", path, body) }

func (p *phone) send(method, path string, body any) (object, error) {
	data := []byte("{}")
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	request, err := http.NewRequest(method, "http://"+p.fms.address()+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	if p.token != "" {
		request.Header.Set("Authorization", "Bearer "+p.token)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	var parsed any
	if len(answer) > 0 && strings.Contains(response.Header.Get("Content-Type"), "json") {
		if err = json.Unmarshal(answer, &parsed); err != nil {
			return nil, fmt.Errorf("%s %s answered something that is not JSON: %w", method, path, err)
		}
	}
	result, _ := parsed.(object)
	if response.StatusCode >= 300 {
		message, _ := result["error"].(string)
		if message == "" {
			message = "no reason given"
		}
		return result, &refused{response.StatusCode, message}
	}
	return result, nil
}

// submit sends a page's form. A page that refuses one shows itself again and says why in it, so ask afterwards.
func (p *phone) submit(path string, form url.Values) error {
	request, err := http.NewRequest("POST", "http://"+p.fms.address()+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Authorization", "Bearer "+p.token)
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return &refused{response.StatusCode, "the form was refused"}
	}
	return nil
}

// listen opens a websocket and hands every message on until it closes. The channel says why it closed.
func (p *phone) listen(path string, message func(kind string, data json.RawMessage)) (chan error, func(), error) {
	header := http.Header{}
	if p.token != "" {
		header.Set("Authorization", "Bearer "+p.token)
	}
	connection, response, err := websocket.DefaultDialer.Dial("ws://"+p.fms.address()+path, header)
	if err != nil {
		if response != nil {
			return nil, nil, &refused{response.StatusCode, err.Error()}
		}
		return nil, nil, err
	}
	closed := make(chan error, 1)
	go func() {
		for {
			var one struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if err := connection.ReadJSON(&one); err != nil {
				closed <- err
				return
			}
			message(one.Type, one.Data)
		}
	}()
	return closed, func() { connection.Close() }, nil
}

// fatal ends within at once.
type fatal struct{ error }

// within asks again until there is no error or the time is over, and then returns the last one.
func within(timeout time.Duration, ask func() error) error {
	begin := time.Now()
	for {
		err := ask()
		if err == nil {
			return nil
		}
		var stop fatal
		if errors.As(err, &stop) {
			return stop.error
		}
		if time.Since(begin) > timeout {
			return fmt.Errorf("not within %v: %w", timeout, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
