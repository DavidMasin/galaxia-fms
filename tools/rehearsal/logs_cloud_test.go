package main

import (
	"math"
	"os"
	"testing"
)

// A log made by hand, as WPILib's file format says: the name of a value, then two of its values.
func TestFlashInLog(t *testing.T) {
	data := []byte("WPILOG\x00\x01\x02\x00\x00\x00{}")
	record := func(id byte, us uint32, payload []byte) {
		data = append(data, 0x30, id, byte(len(payload)), byte(us), byte(us>>8), byte(us>>16), byte(us>>24))
		data = append(data, payload...)
	}
	text := func(s string) []byte { return append([]byte{byte(len(s)), 0, 0, 0}, s...) }
	start := append([]byte{0, 7, 0, 0, 0}, text("NT:"+flashValue)...)
	record(0, 1, append(append(start, text("boolean")...), text("")...))
	record(7, 2_000_000, []byte{0})
	record(7, 3_500_000, []byte{1})
	record(7, 1_900_000, []byte{0}) // Later in the file and earlier in time.
	begin, flash, err := flashInLog(data)
	if err != nil || math.Abs(begin-1.9) > 1e-9 || math.Abs(flash-3.5) > 1e-9 {
		t.Fatal(begin, flash, err)
	}
	if _, _, err = flashInLog(data[:len(data)-1]); err == nil {
		t.Fatal("a log that is cut off is not noticed")
	}
	if real := os.Getenv("WPILOG"); real != "" { // One from elsewhere, by hand.
		if data, err = os.ReadFile(real); err != nil {
			t.Fatal(err)
		}
		t.Log(flashInLog(data))
	}
}
