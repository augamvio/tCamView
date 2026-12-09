package main

import "testing"

func TestShouldPersistSettings(t *testing.T) {
	tests := []struct {
		name                                               string
		primary, resetPending, alreadySaved, clipboardMode bool
		want                                               bool
	}{
		{name: "primary camera exit", primary: true, want: true},
		{name: "primary clipboard exit", primary: true, clipboardMode: true, want: false},
		{name: "primary after camera resume", primary: true, want: true},
		{name: "secondary camera exit", primary: false, want: false},
		{name: "secondary clipboard exit", clipboardMode: true, want: false},
		{name: "reset then camera exit", primary: true, resetPending: true, want: false},
		{name: "reset then clipboard exit", primary: true, resetPending: true, clipboardMode: true, want: false},
		{name: "already saved", primary: true, alreadySaved: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldPersistSettings(tt.primary, tt.resetPending, tt.alreadySaved, tt.clipboardMode)
			if got != tt.want {
				t.Fatalf("shouldPersistSettings()=%t, want %t", got, tt.want)
			}
		})
	}
}
