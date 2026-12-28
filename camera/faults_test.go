package camera

import (
	"errors"
	"github.com/stretchr/testify/assert"
	"io/fs"
	"net"
	"os/exec"
	"syscall"
	"testing"
)

func TestFaultsSayWhatToDo(t *testing.T) {
	usb, network, pi := Source{Kind: KindUSB}, Source{Kind: KindNetwork}, Source{Kind: KindPi}
	for _, test := range []struct {
		source      Source
		err         error
		state, says string
	}{
		// The program is gone, not the camera.
		{usb, &fs.PathError{Op: "fork/exec", Path: "ffmpeg", Err: syscall.ENOENT}, StateError, "part of the camera program is missing"},
		{pi, &exec.Error{Name: "rpicam-vid", Err: exec.ErrNotFound}, StateError, "install.sh"},
		{usb, errors.New("/dev/video0: No such file or directory"), StateUnplugged, "not plugged in"},
		{usb, errors.New("ioctl(VIDIOC_STREAMON): No space left on device"), StateError, "USB port"},
		{usb, errors.New("Could not run graph (sometimes caused by a device already in use by other application)"),
			StateBusy, "Another program"},
		{network, errors.New("Server returned 403 Forbidden (access denied)"), StateError, "refuses"},
	} {
		state, problem := explain(test.source, test.err)
		assert.Equal(t, test.state, state, test.err)
		assert.Contains(t, problem, test.says)
	}
}

func TestAdviceComesOnlyAfterSeveralFailures(t *testing.T) {
	assert.Equal(t, cameraStopped, adviseAfter(keepsStopping-1, Source{Kind: KindUSB}, cameraStopped))
	assert.Contains(t, adviseAfter(keepsStopping, Source{Kind: KindUSB}, cameraStopped), "another USB port")
	assert.Contains(t, adviseAfter(keepsStopping, Source{Kind: KindNetwork}, cameraStopped), "Wi-Fi")
	assert.Equal(t, "Known.", adviseAfter(100, Source{Kind: KindUSB}, "Known."))
}

func TestOffField(t *testing.T) {
	ip := func(text string) net.IP { return net.ParseIP(text).To4() }
	assert.Empty(t, offField([]net.IP{ip("192.168.1.4"), ip("10.0.100.7")}), "on both is fine")
	assert.Contains(t, offField([]net.IP{ip("192.168.1.4"), ip("169.254.3.3")}), "as 192.168.1.4.")
	assert.Contains(t, offField([]net.IP{ip("169.254.3.3")}), "gave it no address")
	assert.Contains(t, offField(nil), "not on the field's network")
}

func TestWhyNotTaken(t *testing.T) {
	// The words that a driver station PC with the program from before answers with are known too.
	assert.Contains(t, whyNotTaken("too many cameras"), "Remove one")
	assert.Contains(t, whyNotTaken("could not save the picture"), "disk")
	assert.Contains(t, whyNotTaken("only from the field's own network"), "field's network")
	assert.Contains(t, whyNotTaken("dial tcp: i/o timeout"), "does not answer")
}

func TestPlainDisk(t *testing.T) {
	assert.Contains(t, plainDisk(&fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}), "disk is full")
	assert.Contains(t, plainDisk(&fs.PathError{Op: "mkdir", Path: "x", Err: fs.ErrPermission}), "does not let")
	assert.Equal(t, "strange", plainDisk(errors.New("strange")))
}

// Only that the computer can be asked, on Windows too: whether it is a laptop is for it to say.
func TestAsksForABattery(t *testing.T) {
	t.Logf("a battery: %t", hasBattery())
}
