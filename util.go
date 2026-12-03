package main

import "strconv"

func floatStr(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }
