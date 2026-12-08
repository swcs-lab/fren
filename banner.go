// Package banner mencetak branding startup dari banner.txt (go:embed).
package banner

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
)

//go:embed banner.txt
var Art string

type Info struct {
	Name         string
	Version      string
	Commit       string
	BuildDate    string
	GoVersion    string
	OSArch       string
	Port         string
	Storage      string
	DashboardURL string
	HealthURL    string
}

type Options struct {
	TTY   bool
	Width int
	Color bool
}

// Print menulis banner jika terminal cukup lebar. Mengembalikan false bila dilewati.
func Print(w io.Writer, info Info, opts Options) (bool, error) {
	if !opts.TTY || opts.Width < 100 {
		return false, nil
	}
	art := strings.TrimRight(Art, "\n")
	lines := []string{
		art,
		"",
		fmt.Sprintf("  %s  %s", info.Name, info.Version),
		fmt.Sprintf("  commit %s · built %s · %s · %s", shortCommit(info.Commit), info.BuildDate, info.GoVersion, info.OSArch),
		fmt.Sprintf("  dashboard %s  ·  health %s", info.DashboardURL, info.HealthURL),
		"  storage " + info.Storage,
	}
	for _, line := range lines {
		if opts.Color {
			line = "\x1b[36m" + line + "\x1b[0m"
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return true, err
		}
	}
	return true, nil
}

func shortCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	if commit == "" {
		return "dev"
	}
	return commit
}
