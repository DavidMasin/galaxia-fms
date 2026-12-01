// An interactive command line session with a switch, over Telnet or SSH. Switch command lines are made for
// people: the session reads until the text looks like a prompt, as a person would wait for one.

package fieldctl

import (
	"bytes"
	"context"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// Terminal is one command line session.
type Terminal interface {
	Send(text string)
	// ReadUntil returns what arrived until done accepts it or the time is up.
	ReadUntil(done func(string) bool, timeout time.Duration) (string, error)
	// Command sends a line and returns its output, up to the next prompt.
	Command(command string, timeout time.Duration) (string, error)
	Close() error
}

func dialTerminal(ctx context.Context, settings SwitchSettings) (Terminal, error) {
	address := settings.Address
	if settings.Protocol == "ssh" {
		if !strings.Contains(address, ":") {
			address += ":22"
		}
		return dialSsh(ctx, address, settings)
	}
	if !strings.Contains(address, ":") {
		address += ":23"
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	terminal := newStreamTerminal(conn, conn, conn)
	terminal.telnet = true
	go terminal.pump()
	return terminal, nil
}

func dialSsh(ctx context.Context, address string, settings SwitchSettings) (Terminal, error) {
	// ProCurve switches of the field's age only speak old key exchanges and ciphers, so they are allowed here, for
	// a switch on the field's own network.
	config := &ssh.ClientConfig{
		User: settings.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(settings.Password),
			ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = settings.Password
				}
				return answers, nil
			}),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
		Config: ssh.Config{
			KeyExchanges: []string{"curve25519-sha256", "ecdh-sha2-nistp256", "diffie-hellman-group14-sha256",
				"diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1", "diffie-hellman-group-exchange-sha1"},
			Ciphers: []string{"aes128-ctr", "aes192-ctr", "aes256-ctr", "aes128-gcm@openssh.com", "aes128-cbc",
				"3des-cbc"},
		},
		HostKeyAlgorithms: []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "rsa-sha2-256", "ssh-rsa", "ssh-dss"},
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	clientConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		return nil, err
	}
	client := ssh.NewClient(clientConn, channels, requests)
	session, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}
	modes := ssh.TerminalModes{ssh.ECHO: 0}
	if err = session.RequestPty("vt100", 200, 120, modes); err != nil {
		client.Close()
		return nil, err
	}
	stdin, _ := session.StdinPipe()
	stdout, _ := session.StdoutPipe()
	if err = session.Shell(); err != nil {
		client.Close()
		return nil, err
	}
	terminal := newStreamTerminal(stdout, stdin, client)
	go terminal.pump()
	return terminal, nil
}

// streamTerminal turns a byte stream into the Terminal operations.
type streamTerminal struct {
	reader io.Reader
	writer io.Writer
	closer io.Closer
	telnet bool

	mutex   sync.Mutex
	buffer  bytes.Buffer
	changed chan struct{}
	err     error
}

func newStreamTerminal(reader io.Reader, writer io.Writer, closer io.Closer) *streamTerminal {
	return &streamTerminal{reader: reader, writer: writer, closer: closer, changed: make(chan struct{}, 1)}
}

func (terminal *streamTerminal) pump() {
	chunk := make([]byte, 4096)
	for {
		n, err := terminal.reader.Read(chunk)
		data := chunk[:n]
		if terminal.telnet {
			data = terminal.negotiate(data)
		}
		terminal.mutex.Lock()
		terminal.buffer.Write(data)
		if err != nil {
			terminal.err = err
		}
		terminal.mutex.Unlock()
		select {
		case terminal.changed <- struct{}{}:
		default:
		}
		if err != nil {
			return
		}
	}
}

// Telnet commands. The session refuses every option, which leaves a plain line-mode terminal; switches accept it.
const (
	telnetIac  = 255
	telnetDont = 254
	telnetDo   = 253
	telnetWont = 252
	telnetWill = 251
	telnetSb   = 250
	telnetSe   = 240
)

func (terminal *streamTerminal) negotiate(data []byte) []byte {
	var out, reply []byte
	for i := 0; i < len(data); i++ {
		if data[i] != telnetIac || i+1 >= len(data) {
			out = append(out, data[i])
			continue
		}
		command := data[i+1]
		switch {
		case command == telnetIac:
			out = append(out, telnetIac)
			i++
		case (command == telnetDo || command == telnetDont || command == telnetWill || command == telnetWont) &&
			i+2 < len(data):
			option := data[i+2]
			if command == telnetDo {
				reply = append(reply, telnetIac, telnetWont, option)
			} else if command == telnetWill {
				// Let the switch echo and suppress go-ahead, which every switch expects.
				if option == 1 || option == 3 {
					reply = append(reply, telnetIac, telnetDo, option)
				} else {
					reply = append(reply, telnetIac, telnetDont, option)
				}
			}
			i += 2
		case command == telnetSb:
			for i < len(data)-1 && !(data[i] == telnetIac && data[i+1] == telnetSe) {
				i++
			}
			i++
		default:
			i++
		}
	}
	if len(reply) > 0 {
		_, _ = terminal.writer.Write(reply)
	}
	return out
}

func (terminal *streamTerminal) Send(text string) {
	_, _ = terminal.writer.Write([]byte(text))
}

func (terminal *streamTerminal) ReadUntil(done func(string) bool, timeout time.Duration) (string, error) {
	deadline := time.After(timeout)
	for {
		terminal.mutex.Lock()
		text := terminal.buffer.String()
		err := terminal.err
		if done(text) || err != nil {
			terminal.buffer.Reset()
			terminal.mutex.Unlock()
			if err == io.EOF {
				err = fmt.Errorf("the switch closed the connection")
			}
			if done(text) {
				err = nil
			}
			return text, err
		}
		terminal.mutex.Unlock()
		select {
		case <-terminal.changed:
		case <-deadline:
			terminal.mutex.Lock()
			text = terminal.buffer.String()
			terminal.buffer.Reset()
			terminal.mutex.Unlock()
			return text, fmt.Errorf("no answer from the switch")
		}
	}
}

func (terminal *streamTerminal) Command(command string, timeout time.Duration) (string, error) {
	terminal.Send(command + "\r")
	return terminal.ReadUntil(func(text string) bool {
		cleaned := ansiPattern.ReplaceAllString(text, "")
		if strings.Contains(strings.ToLower(cleaned), "-- more --") {
			terminal.Send(" ")
			return false
		}
		lines := strings.Split(strings.ReplaceAll(cleaned, "\r", "\n"), "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		// "Do you want to save current configuration [y/n]?" on leaving; the field app always saves first.
		if strings.HasSuffix(strings.ToLower(last), "[y/n]?") || strings.HasSuffix(strings.ToLower(last), "(y/n)?") {
			terminal.Send("y")
			return false
		}
		return len(lines) > 1 && promptPattern.MatchString(last)
	}, timeout)
}

func (terminal *streamTerminal) Close() error {
	return terminal.closer.Close()
}
