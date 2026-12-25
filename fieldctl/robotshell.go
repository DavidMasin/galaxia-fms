// Signing in to the robot over SSH, to run the few commands robotaccess.go needs.

package fieldctl

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net"
	"strings"
	"sync"
	"time"
)

// Robot signs in to the robot at the first of the addresses that answers.
func (real *RealHardware) Robot(ctx context.Context, addresses []string, login RobotLogin) (RobotShell, RobotLogin,
	error) {
	var firstErr error
	for _, address := range addresses {
		if _, _, err := net.SplitHostPort(address); err != nil {
			address = net.JoinHostPort(address, "22")
		}
		dialer := net.Dialer{Timeout: 4 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			var shell RobotShell
			if shell, login, err = signInToRobot(ctx, conn, address, login); err == nil {
				return shell, login, nil
			}
			if errors.Is(err, ErrRobotLogin) || errors.Is(err, ErrRobotHostKey) {
				return nil, login, err
			}
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, login, firstErr
}

func signInToRobot(ctx context.Context, conn net.Conn, address string, login RobotLogin) (RobotShell, RobotLogin,
	error) {
	known, wrongKey, offered := login, false, false
	config := &ssh.ClientConfig{
		User: login.user(),
		Auth: []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
			offered = true
			return login.password(), nil
		})},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			text := key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
			if login.HostKey != "" && login.HostKey != text {
				wrongKey = true
				return ErrRobotHostKey
			}
			known.HostKey = text
			return nil
		},
	}
	if kind, _, found := strings.Cut(login.HostKey, " "); found {
		// Ask for the kind of key kept, or a robot with several could answer with another of its own.
		config.HostKeyAlgorithms = []string{kind}
		if kind == ssh.KeyAlgoRSA {
			config.HostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
		}
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	clientConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		switch {
		case wrongKey || strings.Contains(err.Error(), "no common algorithm for host key"):
			err = ErrRobotHostKey
		case offered && strings.Contains(err.Error(), "unable to authenticate"):
			err = ErrRobotLogin
		}
		return nil, login, err
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(clientConn, channels, requests)
	// A robot that goes away in the middle of a command would never answer it.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	return &sshRobot{client: client, stop: stop}, known, nil
}

type sshRobot struct {
	client *ssh.Client
	stop   func() bool
}

func (robot *sshRobot) Close() {
	robot.stop()
	robot.client.Close()
}

func (robot *sshRobot) Run(command, input string) (string, error) {
	session, err := robot.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	var output, problem bytes.Buffer
	session.Stdin, session.Stdout, session.Stderr = strings.NewReader(input), &output, &problem
	err = robotError(session.Run(command), &output, &problem)
	return output.String(), err
}

// robotError gives a command that failed the robot's own words for it.
func robotError(err error, output, problem *bytes.Buffer) error {
	if err == nil {
		return nil
	}
	if said := cmp.Or(strings.TrimSpace(problem.String()), strings.TrimSpace(output.String())); said != "" {
		return errors.New(said)
	}
	return fmt.Errorf("the robot did not finish: %w", err)
}

func (robot *sshRobot) Trial(command, prompt string, prove func() error, answer string) (string, error) {
	session, err := robot.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		return "", err
	}
	output := &promptWriter{prompt: prompt, found: make(chan struct{})}
	var problem bytes.Buffer
	session.Stdout, session.Stderr = output, &problem
	if err = session.Start(command); err != nil {
		return "", err
	}
	ended := make(chan error, 1)
	go func() { ended <- session.Wait() }()
	select {
	case err = <-ended:
		// It failed before its question, or had none to ask.
		return output.text.String(), robotError(err, &output.text, &problem)
	case <-output.found:
	}
	if err = prove(); err != nil {
		// Without an answer the robot undoes it, at once if it still hears this.
		stdin.Close()
		return "", err
	}
	if _, err = stdin.Write([]byte(answer)); err != nil {
		return "", err
	}
	err = <-ended
	return output.text.String(), robotError(err, &output.text, &problem)
}

// promptWriter collects a command's output and says when the prompt is in it.
type promptWriter struct {
	prompt string
	found  chan struct{}
	once   sync.Once
	text   bytes.Buffer
}

func (writer *promptWriter) Write(data []byte) (int, error) {
	writer.text.Write(data)
	if strings.Contains(writer.text.String(), writer.prompt) {
		writer.once.Do(func() { close(writer.found) })
	}
	return len(data), nil
}
