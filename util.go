package main

import (
	"runtime/debug"
	"strconv"
)

var freeMem = func() { debug.FreeOSMemory() }

func floatStr(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }
