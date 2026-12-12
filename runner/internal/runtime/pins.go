// Package runtime acquires the private Node runtime and playwright-core that run the slots'
// `playwright run-server` processes: pinned by hash, embedded in the exe or downloaded.
package runtime

import (
	"fmt"
	"path"
	"strings"

	"github.com/Sam-H101/playwright-remote-orchestrator/runner/playwright"
)

// Pin is one artefact: where it comes from and its SHA-256. Size 0 means unknown.
type Pin struct {
	URL    string
	SHA256 string
	Size   int64
}

// File is the artefact's file name (the URL's last element).
func (p Pin) File() string { return path.Base(p.URL) }

// Update with `go run ./tools/updatepins --node <v>`.
var NodeVersion = "22.24.0"

var NodePins = map[string]Pin{ // key "<goos>/<goarch>"
	"windows/amd64": {"https://nodejs.org/dist/v22.24.0/node-v22.24.0-win-x64.zip", "4263b6f719b291ceec663d4416100e745429f3981e76eb97d362409e635e3366", 35732120},
	"windows/arm64": {"https://nodejs.org/dist/v22.24.0/node-v22.24.0-win-arm64.zip", "05f458a6f16a9f035b1ee8e007416892b081fc3e3ce89f8f60feba99a8efae61", 31377385},
	"linux/amd64":   {"https://nodejs.org/dist/v22.24.0/node-v22.24.0-linux-x64.tar.gz", "041b90ba23e6cdf953295aa9eb437e4eba1e161eb492d52b63c1860ae428a463", 56917695},
	"linux/arm64":   {"https://nodejs.org/dist/v22.24.0/node-v22.24.0-linux-arm64.tar.gz", "c43161714546e5d65752727747aa2cec49248b03429bc26d406a8c1b097cee85", 56725471},
}

// PlaywrightVersion is the one runner/playwright pins, which Dependabot updates.
var PlaywrightVersion = playwright.Version

var PlaywrightPins = map[string]string{ // version -> SRI integrity of the registry tarball
	playwright.Version: playwright.Integrity,
}

// NodeEOL is the end-of-life date of each Node major line, for the selfcheck warning.
var NodeEOL = map[string]string{"22": "2027-04-30", "24": "2028-04-30"}

const (
	DefaultNodeMirror  = "https://nodejs.org/dist"
	DefaultNPMRegistry = "https://registry.npmjs.org"
)

// NodeArchive is the archive file name of a Node version for a platform.
func NodeArchive(version, goos, goarch string) (string, error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[goarch]
	if arch == "" {
		return "", fmt.Errorf("no Node build for %s/%s", goos, goarch)
	}
	switch goos {
	case "windows":
		return fmt.Sprintf("node-v%s-win-%s.zip", version, arch), nil
	case "linux":
		return fmt.Sprintf("node-v%s-linux-%s.tar.gz", version, arch), nil
	case "darwin":
		return fmt.Sprintf("node-v%s-darwin-%s.tar.gz", version, arch), nil
	}
	return "", fmt.Errorf("no Node build for %s/%s", goos, goarch)
}

// NodePin returns the pin for a Node version on a platform: the pinned one when the version is the
// pinned one, else one built from the mirror and an explicit SHA-256 (required).
func NodePin(version, goos, goarch, mirror, sha string) (Pin, error) {
	if mirror == "" {
		mirror = DefaultNodeMirror
	}
	mirror = strings.TrimRight(mirror, "/")
	file, err := NodeArchive(version, goos, goarch)
	if err != nil {
		return Pin{}, err
	}
	url := fmt.Sprintf("%s/v%s/%s", mirror, version, file)
	if p, ok := NodePins[goos+"/"+goarch]; ok && version == NodeVersion && sha == "" {
		p.URL = url
		return p, nil
	}
	if sha == "" {
		return Pin{}, fmt.Errorf("node %s is not pinned in this build; pass --node-sha256 with the SHA-256 of %s", version, file)
	}
	return Pin{URL: url, SHA256: strings.ToLower(sha)}, nil
}

// PlaywrightFile is the registry tarball name of a playwright-core version.
func PlaywrightFile(version string) string { return "playwright-core-" + version + ".tgz" }

// PlaywrightPin returns the tarball URL and SRI integrity of a playwright-core version.
func PlaywrightPin(version, registry, integrity string) (url, sri string, err error) {
	if registry == "" {
		registry = DefaultNPMRegistry
	}
	url = fmt.Sprintf("%s/playwright-core/-/%s", strings.TrimRight(registry, "/"), PlaywrightFile(version))
	if integrity != "" {
		return url, integrity, nil
	}
	if sri, ok := PlaywrightPins[version]; ok {
		return url, sri, nil
	}
	return "", "", fmt.Errorf("playwright-core %s is not pinned in this build; pass --playwright-integrity with its sha512 integrity", version)
}
