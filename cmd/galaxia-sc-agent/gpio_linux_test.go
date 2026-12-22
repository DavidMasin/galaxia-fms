package main

import (
	"github.com/stretchr/testify/assert"
	"testing"
	"unsafe"
)

// The kernel refuses a request whose size differs from its own structures (the size is part of the ioctl number).
func TestGpioStructuresHaveTheKernelsSizes(t *testing.T) {
	size := func(request uintptr) uintptr { return request >> 16 & 0x3fff }
	assert.Equal(t, size(gpioGetChipInfo), unsafe.Sizeof(gpioChipInfo{}))
	assert.Equal(t, size(gpioV2GetLine), unsafe.Sizeof(gpioLineRequest{}))
	assert.Equal(t, size(gpioV2SetValues), unsafe.Sizeof(gpioLineValues{}))
	assert.Equal(t, uintptr(288), unsafe.Offsetof(gpioLineRequest{}.flags))
	assert.Equal(t, uintptr(560), unsafe.Offsetof(gpioLineRequest{}.lineCount))
	assert.Equal(t, uintptr(588), unsafe.Offsetof(gpioLineRequest{}.fd))
}
