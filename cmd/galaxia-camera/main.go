// galaxia-camera sends pictures of the field from the cameras of one or more computers to one computer, which shows them
// and keeps the newest ones in a folder. See field-devices/camera/README.md.
//
//	galaxia-camera                 on Windows: sets this computer up, from then on it starts by itself
//	galaxia-camera run             the same in this window; what a Raspberry Pi runs
//	galaxia-camera card            makes a Raspberry Pi's SD card into a field camera's
//	galaxia-camera check           says what works on this computer and what does not
//	galaxia-camera demo            a receiver with simulated cameras, for trying things out
//	galaxia-camera doglog check    whether the recordings, the team's storage and DogLog are in step; see doglog.go
//
// And the parts by themselves:
//
//	galaxia-camera receive -folder C:\Users\Field\Documents\field-cameras
//	galaxia-camera send -to 10.0.100.20 -name field-pc
//	galaxia-camera list
//	galaxia-camera compare before.jpg now.jpg   whether the receiver would say that the camera moved
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/load"
	"io"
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
		if runtime.GOOS != "windows" {
			usage()
		}
		os.Args = append(os.Args, "start") // A double click.
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "start":
		if err = start(ctx, os.Args[2:]); err != nil {
			// The window would be gone before anyone could read it.
			fmt.Printf("\n%v\n\nPress Enter to close this window.", err)
			_, _ = fmt.Scanln()
			os.Exit(1)
		}
	case "keep":
		err = keep(ctx, os.Args[2:])
	case "run":
		err = run(ctx, os.Args[2:])
	case "card":
		err = card(os.Args[2:])
	case "check":
		err = check(ctx)
	case "demo":
		err = demo(ctx, os.Args[2:])
	case "doglog":
		err = dogLog(ctx, os.Args[2:], os.Stdin, os.Stdout)
	case "receive":
		err = receive(ctx, os.Args[2:])
	case "send":
		err = send(ctx, os.Args[2:])
	case "controls": // Started by the program itself.
		err = camera.DoControls(os.Stdin, os.Stdout)
	case "blur-film": // Too.
		err = camera.DoBlur(ctx, os.Stdin, os.Stdout)
	case "compare":
		if len(os.Args) < 4 {
			log.Fatal("Give a picture of the camera from before, and one or more later ones.")
		}
		for _, path := range os.Args[3:] {
			var result string
			if result, err = camera.CompareFiles(os.Args[2], path); err != nil {
				break
			}
			fmt.Printf("%s: %s\n", path, result)
		}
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
	if errors.Is(err, errAlreadyRunning) {
		log.Print(err)
		os.Exit(exitAlreadyRunning)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: galaxia-camera start|run|card|check|demo|doglog|receive|send|list|compare [options]   "+
		"(-h after a command shows its options)")
	os.Exit(2)
}

func receive(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("receive", flag.ExitOnError)
	folder := flags.String("folder", "field-cameras", "where the pictures go")
	port := flags.Int("port", camera.DefaultPort, "port to listen on")
	address := flags.String("address", "", "listen only on this address of this computer, such as 127.0.0.1")
	fms := flags.String("fms", camera.DefaultFms, "the FMS's address, to follow its matches; \"\" for no FMS")
	fmsToken := flags.String("fms-token", "", "an API token of the FMS, when it wants logins")
	fieldApp := flags.String("field-app", "", "the field app's address, to record practice by its timer (default: the "+
		"FMS's computer)")
	recordings := flags.String("recordings", "", "where recordings go (default: recordings in the folder)")
	keepGb := flags.Int64("keep-gb", 100, "delete the oldest recordings above this many GB; 0 keeps all. "+
		"What is chosen on the cameras page wins")
	recordMatches := flags.Bool("record-matches", true, "record every match of the FMS, practice by the field "+
		"app's timer, and every enable of the robot unless that was turned off on the cameras page")
	viewers := flags.String("viewers", "", "addresses of other computers that may look at the pictures, with commas "+
		"between; without this only this computer may")
	phonePort := flags.Int("phone-port", camera.PhonePort, "port for phones that are used as a camera; 0 for none")
	trackerFolder := flags.String("tracker", filepath.Join(camera.SettingsFolder(), "tracker"),
		"folder for the program that follows robots and balls for the field in 3D")
	untilInputEnds := flags.Bool("until-input-ends", false, "stop when the standard input is closed")
	_ = flags.Parse(arguments)
	mayLook, err := camera.ParseViewers(*viewers)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if *untilInputEnds {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			cancel()
		}()
	}

	// The port first: a second copy must not empty the folder that the first one is filling.
	listener, err := net.Listen("tcp", net.JoinHostPort(*address, strconv.Itoa(*port)))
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
	if !*recordMatches {
		receiver.Recorder.OnlyWhenAsked()
	}
	if *fms != "" {
		receiver.Fms, err = camera.NewFmsFollower(*fms, *fmsToken, receiver, receiver.Recorder, *recordMatches)
		if err != nil {
			return err
		}
	}
	if err := camera.StartDogLog(ctx, receiver.Recorder, receiver.Fms); err != nil {
		log.Printf("No recording goes to DogLog: %v", err) // The recordings go on all the same.
	}
	if receiver.Fms != nil {
		go receiver.Fms.Run(ctx)
		go camera.NewEnableFollower(receiver.Fms, receiver.Recorder).Run(ctx)
		go camera.NewMissedEnables(receiver.Fms, receiver.Recorder).Run(ctx)
		if *recordMatches {
			receiver.Practice, err = camera.NewPracticeFollower(*fieldApp, receiver.Fms, receiver.Recorder)
			if err != nil {
				return err
			}
			go receiver.Practice.Run(ctx)
		}
	}
	blurred := make(chan struct{})
	go func() {
		defer close(blurred)
		ffmpeg, err := findFFmpeg()
		program, itself := os.Executable()
		if err = errors.Join(err, itself); err != nil {
			log.Printf("Films cannot be blurred, and those that have to be stay on this computer: %v", err)
			return
		}
		receiver.Recorder.Blur(ctx, ffmpeg, camera.BlurIn(program), nil)
	}()
	ffmpeg, ffmpegErr := findFFmpeg()
	go receiver.Recorder.MakePreviews(ctx, ffmpeg, ffmpegErr)
	recorded := make(chan struct{})
	go func() {
		receiver.Recorder.Run(ctx.Done())
		close(recorded)
	}()
	go load.Watch(ctx, receiver.Recorder.Films)
	if ffmpeg, err := findFFmpeg(); err == nil {
		go receiver.Recorder.ShareClips(ctx, ffmpeg)
	}
	receiver.Tracker = camera.NewTracker(ctx, receiver, *trackerFolder, strconv.Itoa(*port))
	tracked := make(chan struct{})
	go func() {
		receiver.Tracker.Run(ctx)
		close(tracked)
	}()
	receiver.Viewers, receiver.ViewersFile = mayLook, guard.ViewersPath()
	go camera.AnswerFinders(ctx, receiver.ID(), *address, *port)
	server := &http.Server{Handler: receiver, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	go receiver.Run(ctx.Done())
	if *phonePort != 0 {
		go func() {
			listener, err := net.Listen("tcp", net.JoinHostPort(*address, strconv.Itoa(*phonePort)))
			if err == nil {
				err = receiver.ServePhones(ctx, listener)
			}
			if err != nil {
				log.Printf("Phones cannot be used as cameras: %v", err)
			}
		}()
	}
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
	<-blurred
	<-tracked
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
		servers[i] = camera.WithPort(address)
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	chosen, err := chooseCameras(ctx, ffmpeg, *device)
	if err != nil {
		return err
	}
	key, err := camera.KeptComputerKey(filepath.Join(camera.SettingsFolder(), "send-key.txt"))
	if err != nil {
		return fmt.Errorf("this computer's key could not be made: %w", err)
	}
	log.Printf("If the receiving computer asks whether to let this one in, its code is %s", key.Code())
	var running sync.WaitGroup
	for i, device := range chosen {
		sender := camera.Sender{Name: *name, Servers: servers, FFmpeg: ffmpeg, Rate: *rate, Key: key,
			Source: camera.Source{Kind: device.Kind, ID: device.ID}}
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
