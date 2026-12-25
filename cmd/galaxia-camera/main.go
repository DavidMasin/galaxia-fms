// galaxia-camera sends still pictures of the field from a USB camera to one computer, which keeps the newest ones in
// a folder. See field-devices/camera/README.md.
//
//	galaxia-camera receive -folder C:\Users\Field\Documents\field-cameras
//	galaxia-camera send -to 10.0.100.20 -name field-pc
//	galaxia-camera list
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		usage()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "receive":
		err = receive(ctx, os.Args[2:])
	case "send":
		err = send(ctx, os.Args[2:])
	case "list":
		var ffmpeg string
		if ffmpeg, err = findFFmpeg(); err == nil {
			for _, device := range camera.Devices(ffmpeg) {
				fmt.Printf("%s\n    %s\n", device.Name, device.ID)
			}
		}
	default:
		usage()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: galaxia-camera receive|send|list [options]   (-h after a command shows its options)")
	os.Exit(2)
}

func receive(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("receive", flag.ExitOnError)
	folder := flags.String("folder", "field-cameras", "where the pictures go")
	port := flags.Int("port", camera.DefaultPort, "port to listen on")
	fms := flags.String("fms", camera.DefaultFms, "the FMS's address, to follow its matches; \"\" for no FMS")
	fmsToken := flags.String("fms-token", "", "an API token of the FMS, when it wants logins")
	recordings := flags.String("recordings", "", "where recordings go (default: recordings in the folder)")
	keepGb := flags.Int64("keep-gb", 50, "delete the oldest recorded matches above this many GB; 0 keeps all")
	recordMatches := flags.Bool("record-matches", true, "record every match of the FMS")
	_ = flags.Parse(arguments)

	// The port first: a second copy must not empty the folder that the first one is filling.
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(*port))
	if err != nil {
		return fmt.Errorf("is it already running? %w", err)
	}
	receiver, err := camera.NewReceiver(*folder)
	if err != nil {
		return err
	}
	if *recordings == "" {
		*recordings = filepath.Join(*folder, "recordings")
	}
	if receiver.Recorder, err = camera.NewRecorder(*recordings, *keepGb<<30); err != nil {
		return err
	}
	if *fms != "" {
		receiver.Fms, err = camera.NewFmsFollower(*fms, *fmsToken, receiver, receiver.Recorder, *recordMatches)
		if err != nil {
			return err
		}
		go receiver.Fms.Run(ctx)
	}
	recorded := make(chan struct{})
	go func() {
		receiver.Recorder.Run(ctx.Done())
		close(recorded)
	}()
	server := &http.Server{Handler: receiver, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	go receiver.Run(ctx.Done())
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	log.Printf("Waiting for cameras. See them on this computer at http://localhost:%d", *port)
	log.Printf("Pictures are in %s. Ctrl+C stops and deletes them.", *folder)
	log.Printf("Recordings are in %s, and stay there.", *recordings)
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	receiver.Clear()
	<-recorded
	return nil
}

func send(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("send", flag.ExitOnError)
	to := flags.String("to", "", "address of the computer that receives, such as 10.0.100.20; several with commas between")
	name := flags.String("name", "", "what to call this camera: small letters, digits and dashes")
	device := flags.String("camera", "", "which camera, by a part of its name (see list), or \"all\"; asks when there are several")
	rate := flags.Float64("rate", 30, "pictures a second in the live view, 1 to 30")
	_ = flags.Parse(arguments)
	if *to == "" || !camera.ValidName(*name) {
		return errors.New("-to and -name are needed; a name is 1-30 small letters, digits and dashes")
	}
	if *rate < 1 || *rate > 30 {
		return errors.New("-rate is 1 to 30")
	}
	servers := strings.Split(*to, ",")
	for i, address := range servers {
		servers[i] = strings.TrimSpace(address)
		if _, _, err := net.SplitHostPort(servers[i]); err != nil {
			servers[i] = net.JoinHostPort(servers[i], strconv.Itoa(camera.DefaultPort))
		}
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	chosen, err := chooseCameras(ctx, ffmpeg, *device)
	if err != nil {
		return err
	}
	var running sync.WaitGroup
	for i, device := range chosen {
		sender := camera.Sender{Name: *name, Servers: servers, FFmpeg: ffmpeg, Device: device.ID, Rate: *rate}
		if i > 0 {
			sender.Name += "-" + strconv.Itoa(i+1)
		}
		if !camera.ValidName(sender.Name) {
			return errors.New("the name is too long for several cameras")
		}
		log.Printf("%s is the camera %q", sender.Name, device.Name)
		running.Go(func() { sender.Run(ctx) })
	}
	running.Wait()
	return nil
}

func chooseCameras(ctx context.Context, ffmpeg, wanted string) ([]camera.Device, error) {
	all := wanted == "all"
	if all {
		wanted = ""
	}
	said := false
	for {
		found := []camera.Device{}
		for _, device := range camera.Devices(ffmpeg) {
			if strings.Contains(strings.ToLower(device.Name+" "+device.ID), strings.ToLower(wanted)) {
				found = append(found, device)
			}
		}
		if len(found) == 1 || all && len(found) > 0 {
			return found, nil
		}
		if len(found) > 1 {
			return ask(found)
		}
		if !said {
			log.Print("No camera found. Plug it in; this keeps looking.")
			said = true
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

func ask(devices []camera.Device) ([]camera.Device, error) {
	fmt.Println("Which camera looks at the field?")
	for i, device := range devices {
		fmt.Printf("  %d  %s\n", i+1, device.Name)
	}
	fmt.Println("  a  all of them")
	input := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Number, or a: ")
		if !input.Scan() {
			return nil, errors.New("there are several cameras: choose one with -camera")
		}
		answer := strings.ToLower(strings.TrimSpace(input.Text()))
		if answer == "a" {
			return devices, nil
		}
		number, err := strconv.Atoi(answer)
		if err == nil && number >= 1 && number <= len(devices) {
			return devices[number-1 : number], nil
		}
	}
}

// findFFmpeg looks beside this program first, where the ready-made folder has it.
func findFFmpeg() (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), name)
		if _, err := os.Stat(beside); err == nil {
			return beside, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", errors.New("ffmpeg is missing: put it beside this program, or install it")
	}
	return path, nil
}
