package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// How an evening ends.
const (
	endKindly   = "the window is closed"
	endPowerCut = "the power is cut"
	endLostTail = "the power is cut and the disk loses the last moment"
)

type fms struct {
	command *exec.Cmd
	port    int
	log     string
	exited  chan error
}

type object = map[string]any

var client = &http.Client{Timeout: 20 * time.Second}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// start runs the FMS on the week's data and waits until it answers.
func (s *soak) start() error {
	port, err := freePort()
	if err != nil {
		return err
	}
	f := &fms{port: port, log: filepath.Join(s.logs, fmt.Sprintf("evening-%02d.log", s.evening)), exited: make(chan error, 1)}
	out, err := os.Create(f.log)
	if err != nil {
		return err
	}
	f.command = exec.Command(s.binary, "-dev", "-no-window", "-port", fmt.Sprint(port), "-data", s.data)
	f.command.Dir = s.repository
	f.command.Stdout, f.command.Stderr = out, out
	if err = f.command.Start(); err != nil {
		return err
	}
	go func() {
		f.exited <- f.command.Wait()
		out.Close()
	}()
	s.fms = f
	deadline := time.Now().Add(40 * time.Second)
	for {
		if _, err = s.get("/api/v1/health"); err == nil {
			return nil
		}
		select {
		case <-f.exited:
			tail, _ := os.ReadFile(f.log)
			return fmt.Errorf("the FMS does not start: %s", lastLines(string(tail), 15))
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			_ = f.command.Process.Kill()
			return fmt.Errorf("the FMS does not answer: %w", err)
		}
	}
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(lines[max(0, len(lines)-count):], "\n")
}

// end stops the FMS, kindly or not, and looks at what it said meanwhile.
func (s *soak) end(how string) {
	f := s.fms
	if how == endKindly {
		_ = f.command.Process.Signal(syscall.SIGTERM)
	} else {
		_ = f.command.Process.Kill()
	}
	select {
	case <-f.exited:
	case <-time.After(15 * time.Second):
		s.check("the FMS ends when it is asked to", errors.New("it went on for 15 s"))
		_ = f.command.Process.Kill()
		<-f.exited
	}
	text, _ := os.ReadFile(f.log)
	for _, bad := range []string{"panic:", "panic serving", "fatal error:", "DATA RACE", "goroutine leak", "all goroutines are asleep"} {
		if at := strings.Index(string(text), bad); at >= 0 {
			piece := string(text[at:min(len(text), at+3000)])
			s.check("the FMS says nothing alarming ("+bad+")", errors.New(piece))
		}
	}
	held := strings.Count(string(text), "the arena was held for")
	s.check("the arena's loop is never held up", countError(held, "times, see "+f.log))
	s.fms = nil
}

func countError(count int, what string) error {
	if count == 0 {
		return nil
	}
	return fmt.Errorf("%d %s", count, what)
}

// running reports the FMS's memory, open files and whether it is still there.
func (f *fms) running() (rssKb, files int, err error) {
	select {
	case err = <-f.exited:
		f.exited <- err
		return 0, 0, fmt.Errorf("the FMS ended by itself: %v", err)
	default:
	}
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", f.command.Process.Pid))
	if err != nil {
		return 0, 0, nil // Not a Linux: nothing to measure.
	}
	for _, line := range strings.Split(string(status), "\n") {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "VmRSS:" {
			rssKb, _ = strconv.Atoi(fields[1])
		}
	}
	entries, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", f.command.Process.Pid))
	return rssKb, len(entries), nil
}

type refused struct {
	status int
	body   string
}

func (r *refused) Error() string { return fmt.Sprintf("%d: %s", r.status, r.body) }

func (s *soak) get(path string) (object, error)            { return s.send("GET", path, nil) }
func (s *soak) post(path string, body any) (object, error) { return s.send("POST", path, body) }

// raw asks the FMS and gives the answer's bytes. Anything but a 2xx is an error.
func (s *soak) raw(method, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", s.fms.port, path), reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode/100 != 2 {
		return nil, &refused{response.StatusCode, lastLines(string(data[:min(len(data), 400)]), 3)}
	}
	return data, nil
}

func (s *soak) send(method, path string, body any) (object, error) {
	data, err := s.raw(method, path, body)
	if err != nil {
		return nil, err
	}
	answer := object{}
	if len(bytes.TrimSpace(data)) > 0 && json.Unmarshal(data, &answer) != nil {
		return nil, fmt.Errorf("%s %s does not answer in JSON: %.200s", method, path, data)
	}
	return answer, nil
}

// serverError reports an answer that says the FMS itself failed. A request that is refused for what it asks is fine.
func serverError(err error) error {
	var no *refused
	if errors.As(err, &no) && no.status < 500 {
		return nil
	}
	return err
}
