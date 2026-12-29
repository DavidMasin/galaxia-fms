package main

import "os"

const unitNameForTest = unitName

func serviceThereForTest() bool {
	_, err := os.Stat(unitPath)
	return err == nil
}
