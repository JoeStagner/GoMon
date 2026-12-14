//go:build !windows

package main

import "fmt"

type unsupportedAdapterProvider struct{}

func newPlatformAdapterProvider() AdapterProvider {
	return unsupportedAdapterProvider{}
}

func (unsupportedAdapterProvider) ListAdapters() ([]Adapter, error) {
	return nil, fmt.Errorf("network adapter counters are currently supported on Windows only")
}
