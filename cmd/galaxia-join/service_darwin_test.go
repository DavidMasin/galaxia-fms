package main

import "os"

const unitNameForTest = label

func serviceThereForTest() bool {
	_, err := os.Stat(plistPath)
	return err == nil || loaded()
}
