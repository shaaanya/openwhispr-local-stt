package main

import "testing"

func TestClean(t *testing.T) {
	got := clean("um so i i think uh the the thing works , you know. hmm it is fine")
	if want := "So I think the thing works, you know. It is fine"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
