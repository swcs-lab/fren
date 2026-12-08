package main

import (
	"testing"
)

func TestPersonFromFile(t *testing.T) {
	cases := map[string]string{
		"dataset/maudy-ayunda-1.jpg": "maudy-ayunda",
		"nagita-slavina-2.jpeg":      "nagita-slavina",
		"person-2-photo.jpg":         "person-2-photo",
		"no-number.jpg":              "no-number",
	}
	for in, want := range cases {
		if got := personFromFile(in); got != want {
			t.Errorf("personFromFile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCLIGuard(t *testing.T) {
	cases := []struct {
		docker string
		args   []string
		want   bool
	}{
		{"true", []string{"vector", "x.png"}, true},
		{"true", []string{"learn", "dataset"}, true},
		{"true", []string{"test", "uji"}, true},
		{"true", []string{"healthcheck"}, false},
		{"true", []string{"serve"}, false},
		{"false", []string{"vector", "x.png"}, false},
		{"false", nil, false},
	}
	for _, c := range cases {
		if got := cliBlocked(c.docker, c.args); got != c.want {
			t.Errorf("cliBlocked(%q,%v)=%v want %v", c.docker, c.args, got, c.want)
		}
	}
}
