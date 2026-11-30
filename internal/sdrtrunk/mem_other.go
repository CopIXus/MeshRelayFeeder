//go:build !linux

package sdrtrunk

func linuxMemBudgetMB() int { return 0 }