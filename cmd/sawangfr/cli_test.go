package main

import (
	"os"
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

func TestDockerBuildBlocksTestMode(t *testing.T) {
	oldBuild := dockerBuild
	oldArgs := os.Args
	defer func() { dockerBuild = oldBuild; os.Args = oldArgs }()

	dockerBuild = "true"
	os.Args = []string{"sawangfr", "vector", "x.png"}
	if err := run(); err == nil || err.Error() != "test mode disabled in container" {
		t.Fatalf("err = %v", err)
	}
}
