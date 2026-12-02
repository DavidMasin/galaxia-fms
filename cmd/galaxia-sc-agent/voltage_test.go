package main

import (
	"bytes"
	"context"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestVoltageFromFrame(t *testing.T) {
	// A PDP's Status3 from device 0: the seventh byte counts 50 mV steps above 4 V.
	volts, from, ok := voltageFromFrame(0x08041480, []byte{0, 0, 0, 0, 0, 0, 170, 0})
	assert.True(t, ok)
	assert.InDelta(t, 12.5, volts, 0.001)
	assert.Equal(t, "the PDP (CAN ID 0)", from)

	// A PDH's status 4 from device 1: twelve bits of 1/128 V, low byte first. The high half of the second byte
	// belongs to something else.
	volts, from, ok = voltageFromFrame(0x08051901, []byte{0x40, 0xf6, 0, 0, 0, 0, 0, 0})
	assert.True(t, ok)
	assert.InDelta(t, 12.5, volts, 0.001)
	assert.Equal(t, "the PDH (CAN ID 1)", from)

	for name, frame := range map[string]struct {
		id   uint32
		data []byte
	}{
		"a motor controller":       {0x02041451, []byte{1, 2, 3, 4, 5, 6, 7, 8}},
		"another PDP message":      {0x08041400, []byte{1, 2, 3, 4, 5, 6, 7, 8}},
		"another PDH message":      {0x08051801, []byte{1, 2, 3, 4, 5, 6, 7, 8}},
		"a PDP message cut short":  {0x08041480, []byte{1, 2, 3}},
		"a PDH message with none":  {0x08051901, nil},
		"another maker's PD board": {0x08091480, []byte{1, 2, 3, 4, 5, 6, 7, 8}},
	} {
		_, _, ok := voltageFromFrame(frame.id, frame.data)
		assert.False(t, ok, name)
	}
}

func TestChooseVoltage(t *testing.T) {
	now := time.Now()
	auto := voltageOptions{source: "auto", topics: []string{"/first", "/second"}}

	latest := &readings{}
	volts, from := latest.choose(auto, now)
	assert.Zero(t, volts)
	assert.Equal(t, "nothing", from)

	// The robot program's topics are read in the order they were given.
	latest.setNt("/second", 12.1)
	volts, from = latest.choose(auto, now)
	assert.Equal(t, 12.1, volts)
	assert.Equal(t, "robot program topic /second", from)
	latest.setNt("/first", 12.3)
	volts, _ = latest.choose(auto, now)
	assert.Equal(t, 12.3, volts)

	// A power distribution board on CAN wins while its reading is fresh.
	latest.setCan(12.6, "the PDH (CAN ID 1)", now.Add(-200*time.Millisecond))
	volts, from = latest.choose(auto, now)
	assert.Equal(t, 12.6, volts)
	assert.Equal(t, "the PDH (CAN ID 1)", from)
	volts, _ = latest.choose(auto, now.Add(2*time.Second))
	assert.Equal(t, 12.3, volts)

	// Each source can be asked for on its own.
	volts, _ = latest.choose(voltageOptions{source: "nt", topics: auto.topics}, now)
	assert.Equal(t, 12.3, volts)
	volts, _ = latest.choose(voltageOptions{source: "can"}, now.Add(2*time.Second))
	assert.Zero(t, volts)
	volts, from = latest.choose(voltageOptions{source: "fixed", fixed: 12}, now)
	assert.Equal(t, 12.0, volts)
	assert.Equal(t, "fixed", from)
	volts, _ = latest.choose(voltageOptions{source: "off"}, now)
	assert.Zero(t, volts)

	// When the robot program goes away its values go with it.
	latest.clearNt()
	volts, from = latest.choose(auto, now.Add(2*time.Second))
	assert.Zero(t, volts)
	assert.Equal(t, "nothing", from)

	// A value that cannot be a battery is not passed on.
	latest.setNt("/first", -3)
	volts, from = latest.choose(auto, now.Add(2*time.Second))
	assert.Zero(t, volts)
	assert.Equal(t, "nothing", from)
}

func TestCheckSource(t *testing.T) {
	for _, source := range []string{"auto", "can", "nt", "fixed", "off"} {
		assert.NoError(t, checkSource(source))
	}
	assert.Error(t, checkSource("battery"))
}

func TestDumpSaysWhenNoServerAnswers(t *testing.T) {
	var out bytes.Buffer
	err := dump(context.Background(), &out, "127.0.0.1:1", "/sys/", 10*time.Millisecond)
	assert.ErrorContains(t, err, "no NetworkTables server answers at 127.0.0.1:1")
}
