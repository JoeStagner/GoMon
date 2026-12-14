//go:build !windows

package main

import "fmt"

func runWidget(*Sampler) error {
	return fmt.Errorf("the GoMon desktop widget is currently supported on Windows only")
}
