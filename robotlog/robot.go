// Package robotlog fetches the log files that a robot's program writes on the robot itself, and cuts the part of one
// enable out of them. WPILib's DataLogManager writes them, and DogLog and others write through it: everything the program
// logged, in one file for each start of the program. It only ever reads from the robot.
package robotlog

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net"
	"path"
	"slices"
	"strings"
	"time"
)

const (
	dialTimeout = 5 * time.Second
	askTimeout  = 5 * time.Second
	mostName    = 200
	ending      = ".wpilog"
)

// folders are where WPILib writes: on a USB stick if there is one, or else in the user's home on a SystemCore and on a
// roboRIO. A SystemCore calls the stick /U and has /u as another name for it, a roboRIO only has /u.
var folders = []string{"/u/logs", "/U/logs", "/home/systemcore/logs", "/home/lvuser/logs"}

// Login is a user of the robot controller.
type Login struct {
	User     string
	Password string
}

// UsualLogins are those that every robot controller has as it comes, a SystemCore's and a roboRIO's. They are printed in
// WPILib's documentation and no secret.
func UsualLogins() []Login {
	return []Login{{"systemcore", "systemcore"}, {"lvuser", ""}}
}

var (
	// ErrLogin means that the robot refuses the login.
	ErrLogin = errors.New("the robot does not accept the login")
	// ErrOtherRobot means that the computer at the robot's address is not one that was accepted before.
	ErrOtherRobot = errors.New("another robot controller than before answers, or this one was set up anew")
)

// File is a log on the robot.
type File struct {
	Folder   string
	Name     string
	Bytes    int64
	Modified time.Time // By the robot's clock.
}

// Robot is a connection to a robot's files.
type Robot struct {
	conn  net.Conn
	ssh   *ssh.Client
	files *sftpClient
	user  string
}

// Dial signs in to the robot at an address with the first login that it takes. accept is given the fingerprint of the
// robot's key before any password is sent, and refuses a robot that is not the one.
func Dial(ctx context.Context, address string, logins []Login, accept func(fingerprint string) bool) (*Robot, error) {
	var err error
	for _, login := range logins {
		var robot *Robot
		if robot, err = dial(ctx, address, login, accept); err == nil || !errors.Is(err, ErrLogin) {
			return robot, err
		}
	}
	return nil, err
}

func dial(ctx context.Context, address string, login Login, accept func(string) bool) (*Robot, error) {
	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, errors.New("the robot's file server does not answer")
	}
	_ = conn.SetDeadline(time.Now().Add(2 * dialTimeout))
	refused, asked := false, false
	config := &ssh.ClientConfig{
		User: login.User,
		// A login without a password is let in before any of these is asked.
		Auth: []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
			asked = true
			return login.Password, nil
		}), ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
			asked = true
			return slices.Repeat([]string{login.Password}, len(questions)), nil
		})},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if !accept(ssh.FingerprintSHA256(key)) {
				refused = true
				return ErrOtherRobot
			}
			return nil
		},
	}
	secure, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		_ = conn.Close()
		switch {
		case refused:
			return nil, ErrOtherRobot
		case asked:
			return nil, ErrLogin
		}
		return nil, fmt.Errorf("the robot's file server and Galaxia do not understand each other: %w", err)
	}
	robot := &Robot{conn: conn, ssh: ssh.NewClient(secure, channels, requests), user: login.User}
	if err = robot.start(); err != nil {
		robot.Close()
		return nil, fmt.Errorf("the robot does not give out files: %w", err)
	}
	robot.idle()
	return robot, nil
}

func (robot *Robot) start() error {
	session, err := robot.ssh.NewSession()
	if err != nil {
		return err
	}
	in, err := session.StdinPipe()
	if err != nil {
		return err
	}
	out, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err = session.RequestSubsystem("sftp"); err != nil {
		return err
	}
	robot.files, err = newSftp(out, in)
	return err
}

// Close ends the connection.
func (robot *Robot) Close() {
	_ = robot.ssh.Close()
	_ = robot.conn.Close()
}

// User is who is signed in on the robot.
func (robot *Robot) User() string { return robot.user }

// alive gives the next question its time. A robot that is switched off does not say so.
func (robot *Robot) alive() { _ = robot.conn.SetDeadline(time.Now().Add(askTimeout)) }

// idle is for while nothing is asked, which may take as long as it likes.
func (robot *Robot) idle() { _ = robot.conn.SetDeadline(time.Time{}) }

// Files lists the logs on the robot, the newest first.
func (robot *Robot) Files() ([]File, error) {
	defer robot.idle()
	list := []File{}
	for _, folder := range folders {
		robot.alive()
		found, err := robot.files.list(folder)
		if errors.Is(err, errNoFile) || errors.Is(err, errDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for name, about := range found {
			file := File{folder, name, about.size, about.modified}
			// The two names of a USB stick show the same files.
			if !about.regular || !isLog(name) || slices.ContainsFunc(list, func(one File) bool {
				return strings.EqualFold(one.Folder, folder) && one.Name == name
			}) {
				continue
			}
			list = append(list, file)
		}
	}
	slices.SortFunc(list, func(a, b File) int {
		if order := b.Modified.Compare(a.Modified); order != 0 {
			return order
		}
		return strings.Compare(b.Name, a.Name)
	})
	return list, nil
}

func isLog(name string) bool {
	return len(name) <= mostName && strings.EqualFold(path.Ext(name), ending) && !strings.HasPrefix(name, ".") &&
		!strings.ContainsFunc(name, func(letter rune) bool { return letter < ' ' || letter == '/' || letter == '\\' })
}
