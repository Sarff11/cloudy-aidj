//go:build !windows

// Package gpuuse reads how busy the app keeps the GPU, on Windows alone.
package gpuuse

import "errors"

// A Meter reads how busy the app keeps the GPU.
type Meter struct{}

// Open fails: only Windows tells.
func Open() (*Meter, error) { return nil, errors.ErrUnsupported }

func (*Meter) Read() (float64, bool) { return 0, false }
func (*Meter) Close()                {}

// Name is the GPU, "" as nothing says.
func Name() string { return "" }
