//go:build !windows

package main

import (
	"errors"
	"time"
)

func hold(time.Duration, []uint32) error { return errors.New("only on Windows") }
