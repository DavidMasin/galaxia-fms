package main

import "fmt"

// FRC CAN identifiers: 5 bits of device type, 8 of manufacturer, 10 of message, 6 of device number.
const (
	canPowerDistribution = 8
	canMakerCtre         = 4
	canMakerRev          = 5
	// The messages that carry the bus voltage (Status3 in WPILib's CTREPDP.cpp, status 4 in its REV PDHFrames.h).
	pdpStatus3 = 0x52
	pdhStatus4 = 0x64
)

// voltageFromFrame reads the battery voltage out of a CAN frame when it is the status message of a power
// distribution board that carries it: CTRE's PDP or REV's PDH.
func voltageFromFrame(id uint32, data []byte) (volts float64, from string, ok bool) {
	deviceType := id >> 24 & 0x1f
	maker := id >> 16 & 0xff
	message := id >> 6 & 0x3ff
	device := id & 0x3f
	if deviceType != canPowerDistribution {
		return 0, "", false
	}
	switch {
	case maker == canMakerCtre && message == pdpStatus3 && len(data) >= 8:
		// One byte: 50 mV a step, starting at 4 V.
		return float64(data[6])*0.05 + 4, fmt.Sprintf("the PDP (CAN ID %d)", device), true
	case maker == canMakerRev && message == pdhStatus4 && len(data) >= 2:
		// Twelve bits, 1/128 V a step.
		raw := uint16(data[0]) | uint16(data[1]&0x0f)<<8
		return float64(raw) * 0.0078125, fmt.Sprintf("the PDH (CAN ID %d)", device), true
	}
	return 0, "", false
}
