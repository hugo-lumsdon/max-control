//go:build ignore

// Run with: go run ./scripts/build.go [--all] [--version v0.1.0]
// Only builders need Go and Node; each output is a self-contained executable.
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func run(directory string, environment []string, name string, args ...string) {
	command := exec.Command(name, args...)
	command.Dir = directory
	command.Env = append(os.Environ(), environment...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if e := command.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func main() {
	all := flag.Bool("all", false, "build Windows, macOS and Linux executables")
	version := flag.String("version", "dev", "version embedded in the executable")
	output := flag.String("out", "release", "output directory")
	skipWeb := flag.Bool("skip-web", false, "reuse an already-built web/dist")
	flag.Parse()
	if _, e := os.Stat("go.mod"); e != nil {
		fmt.Fprintln(os.Stderr, "Run this script from the repository root.")
		os.Exit(1)
	}
	if strings.ContainsAny(*version, " \t\r\n\"'") {
		fmt.Fprintln(os.Stderr, "Version must be a single word.")
		os.Exit(1)
	}
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	if !*skipWeb {
		run("web", nil, npm, "ci")
		run("web", nil, npm, "run", "build")
	}
	if e := os.MkdirAll(*output, 0755); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	targets := [][2]string{{runtime.GOOS, runtime.GOARCH}}
	if *all {
		targets = [][2]string{{"windows", "amd64"}, {"windows", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}, {"linux", "amd64"}, {"linux", "arm64"}, {"linux", "arm"}}
	}
	checksums := strings.Builder{}
	for _, target := range targets {
		system, architecture := target[0], target[1]
		label := system
		if label == "darwin" {
			label = "macos"
		}
		architectureLabel := architecture
		if architecture == "arm" {
			architectureLabel = "armv7"
		}
		name := "max-control-" + label + "-" + architectureLabel
		if system == "windows" {
			name += ".exe"
		}
		destination := filepath.Join(*output, name)
		flags := "-s -w -X maxcontrol/internal/appinfo.Version=" + *version
		run(".", []string{"CGO_ENABLED=0", "GOOS=" + system, "GOARCH=" + architecture, "GOARM=7"}, "go", "build", "-buildvcs=false", "-trimpath", "-ldflags", flags, "-o", destination, "./cmd/server")
		data, e := os.ReadFile(destination)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256(data), name)
		fmt.Println("Built", destination)
	}
	if e := os.WriteFile(filepath.Join(*output, "SHA256SUMS"), []byte(checksums.String()), 0644); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
