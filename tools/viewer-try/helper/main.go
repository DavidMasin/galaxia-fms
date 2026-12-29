// helper is what try.mjs needs and Node.js does not have: a robot that is enabled when it is told to, a page in the same
// kind of window as the driver station app's, and a way to hold programs still as a sleeping computer does.
//
//	helper robot                         a robot on 127.0.0.1:5810 that listens to orders on 127.0.0.1:5899
//	helper window <title> <url> <w> <h>  a window that fills the screen's upper left corner
//	helper hold <seconds> <pid>...       stops programs, and lets them go on
package main

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("robot, window or hold?")
	}
	arguments := os.Args[2:]
	switch os.Args[1] {
	case "robot":
		robot()
	case "window":
		if len(arguments) != 4 {
			log.Fatal("window <title> <url> <width> <height>")
		}
		window(arguments[0], arguments[1], number(arguments[2]), number(arguments[3]))
	case "hold":
		if len(arguments) < 2 {
			log.Fatal("hold <seconds> <pid>...")
		}
		seconds := number(arguments[0])
		var pids []uint32
		for _, pid := range arguments[1:] {
			pids = append(pids, uint32(number(pid)))
		}
		if err := hold(time.Duration(seconds)*time.Second, pids); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("what is %q?", os.Args[1])
	}
}

func number(text string) int {
	value, err := strconv.Atoi(text)
	if err != nil {
		log.Fatal(err)
	}
	return value
}

func window(title, url string, width, height int) {
	if !desktop.NativeAvailable() {
		log.Fatal("there is no WebView2 here")
	}
	window, err := desktop.Open(desktop.Options{Title: title, URL: url, Placed: true, Width: width, Height: height})
	if err != nil {
		log.Fatal(err)
	}
	if !window.Native() {
		log.Fatal("this is a browser's window, not one of WebView2")
	}
	<-window.Done()
}

// The bits of a control word: enabled, autonomous, and that a driver station is there.
const (
	teleop  = 1
	auto    = 3
	present = 32
)

// robot answers each order with the moment it did it, so that the films can be held against it.
func robot() {
	server := nt4.NewServer()
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:5810", server)) }()
	var word atomic.Int64
	word.Store(present)
	tell := func() { server.Set("/FMSInfo/FMSControlWord", "int", "", word.Load()) }
	tell()
	for name, value := range map[string]int64{"teleop": teleop, "auto": auto, "off": 0} {
		http.HandleFunc("/"+name, func(w http.ResponseWriter, _ *http.Request) {
			word.Store(value | present)
			tell()
			_ = json.NewEncoder(w).Encode(map[string]int64{"at": time.Now().UnixMilli()})
		})
	}
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:5899", nil)) }()
	fmt.Println("ready")
	start := time.Now()
	for range time.Tick(20 * time.Millisecond) {
		on, speed := word.Load()&1 == 1, 0.0
		if on {
			speed = 2 + math.Sin(time.Since(start).Seconds())
		}
		server.Set("/Robot/Enabled", "boolean", "", on)
		server.Set("/Robot/Drive/Speed", "double", "m/s", speed)
		server.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 12.6-speed*0.4)
	}
}
