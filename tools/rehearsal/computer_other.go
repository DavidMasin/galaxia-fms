//go:build !linux

package main

import "errors"

func (c *computer) inside(do func() error) error {
	if c == nil {
		return do()
	}
	return errors.New("only Linux has computers inside a computer")
}
