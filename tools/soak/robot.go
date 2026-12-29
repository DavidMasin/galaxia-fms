package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
)

// robot is a pretended robot program on NetworkTables that can be switched off, lose its radio and start anew.
type robot struct {
	listener net.Listener
	lock     sync.Mutex
	program  *nt4.Server // nil while the robot is off or out of reach.
	enabled  bool
	starts   int
}

func newRobot() (*robot, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &robot{listener: listener}
	go func() { _ = http.Serve(listener, r) }()
	return r, nil
}

func (r *robot) address() string { return r.listener.Addr().String() }
func (r *robot) close()          { r.listener.Close() }

func (r *robot) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	r.lock.Lock()
	program := r.program
	r.lock.Unlock()
	if program == nil {
		http.Error(w, "no robot", http.StatusServiceUnavailable)
		return
	}
	program.ServeHTTP(w, request)
}

// on starts the robot program anew: its clock starts at zero and it says who it is.
func (r *robot) on() {
	r.lock.Lock()
	before := r.program
	r.program, r.enabled = nt4.NewServer(), false
	r.starts++
	program, starts := r.program, r.starts
	r.lock.Unlock()
	if before != nil {
		before.DropAll()
	}
	program.Set("/Robot/Metadata/ProjectName", "string", "", "soak-robot")
	program.Set("/Robot/Metadata/GitSHA", "string", "", fmt.Sprintf("%07x", 0xa41b20+starts*4099))
	program.Set("/Robot/Metadata/GitDirty", "string", "", "All changes committed")
	program.Set("/FMSInfo/FMSControlWord", "int", "", int64(32))
}

// off ends the program and every connection, as when the robot is switched off or the radio is out of reach.
func (r *robot) off() {
	r.lock.Lock()
	before := r.program
	r.program, r.enabled = nil, false
	r.lock.Unlock()
	if before != nil {
		before.DropAll()
	}
}

// blink ends every connection while the program goes on.
func (r *robot) blink() {
	r.lock.Lock()
	program := r.program
	r.lock.Unlock()
	if program != nil {
		program.DropAll()
	}
}

func (r *robot) isOn() bool {
	r.lock.Lock()
	defer r.lock.Unlock()
	return r.program != nil
}

func (r *robot) enable(mode string) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.program == nil {
		return
	}
	word := map[string]int64{"auto": 3, "teleop": 1, "disabled": 0}[mode]
	r.enabled = word != 0
	r.program.Set("/FMSInfo/FMSControlWord", "int", "", word|32)
}

// say publishes what a robot says in one loop of its program, and now and then something a program should not say.
func (r *robot) say(random *rand.Rand, step int) {
	r.lock.Lock()
	program := r.program
	r.lock.Unlock()
	if program == nil {
		return
	}
	seconds := float64(step) / 10
	program.Set("/Robot/Arm/Angle", "double", "deg", 50+40*math.Sin(seconds))
	program.Set("/Robot/Arm/MotorTemp", "double", "C", 30+float64(step%600)/20)
	program.Set("/Robot/Arm/AtGoal", "boolean", "", step%7 == 0)
	program.Set("/Robot/Drive/ModuleCurrents", "double[]", "A", []float64{seconds, 2, 3, random.Float64() * 40})
	program.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 12.6-random.Float64())
	program.Set("/Robot/LoopMs", "double", "ms", 6+random.Float64()*5)
	program.Set("/Robot/Console", "string", "", fmt.Sprintf("step %d\n", step))
	switch random.IntN(40) {
	case 0:
		program.Set("/Robot/Arm/Angle", "double", "deg", math.NaN())
	case 1:
		program.Set("/Robot/Arm/MotorTemp", "double", "C", math.Inf(1))
	case 2:
		program.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", -math.MaxFloat64)
	case 3:
		program.Set("/Robot/Console", "string", "", strings.Repeat("a very long line ", 20000))
	case 4:
		program.Set("/Robot/Odd/"+strings.Repeat("deep/", 80)+"value", "double", "", 1.0)
	case 5:
		program.Set("/Robot/Odd/<script>alert(1)</script>", "string", "", "\x00\xff\xfe not text")
	case 6:
		// A topic whose kind is not what its value is.
		program.Set("/Robot/Odd/Mismatch", "double[]", "", "text")
	case 7:
		program.Set("/SmartDashboard/Alerts/errors", "string[]", "", []any{fmt.Sprintf("Alert %d", step%5), int64(4), nil})
	case 8:
		program.Set("/SmartDashboard/Alerts/errors", "string[]", "", []any{})
	case 9:
		program.Set("/Robot/Odd/Raw", "raw", "", make([]byte, 200000))
	case 10:
		program.Set("/Robot/Odd/Many", "double[]", "", make([]float64, 20000))
	case 11:
		program.Set("/Robot/Drive/Pose", "struct:Pose2d", "", []byte{1, 2, 3})
	case 12:
		program.Set("/Robot/Odd/Nothing", "string", "", nil)
	case 13:
		program.Set("", "double", "", 1.0)
	case 14:
		program.Set("/Robot/Odd/Topic"+fmt.Sprint(random.IntN(9000)), "int", "", int64(math.MinInt64))
	}
}
