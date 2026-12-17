package main

import "testing"

func TestIsCLIArgs(t *testing.T) {
	gui := [][]string{
		nil,
		{"--hidden"},
		{"--jump=open"},
		{"--jump=mode:rule"},
		{"linker://import?url=x"},
		{"clash://install-config?url=x"},
	}
	for _, args := range gui {
		if isCLIArgs(args) {
			t.Errorf("isCLIArgs(%q) = true, want GUI", args)
		}
	}
	cli := [][]string{
		{"core", "status"},
		{"core", "switch", "--core", "mihomo"},
		{"--help"},
		{"--version"},
		{"daemon", "run"},
	}
	for _, args := range cli {
		if !isCLIArgs(args) {
			t.Errorf("isCLIArgs(%q) = false, want CLI", args)
		}
	}
}
