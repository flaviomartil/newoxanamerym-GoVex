package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const minGoVersion = "1.22"

type checkStatus int

const (
	statusOK checkStatus = iota
	statusWarn
	statusFail
)

type checkResult struct {
	status checkStatus
	label  string
}

type doctorCheck func() checkResult

func Doctor(projectDir string) int {
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		abs = projectDir
	}

	prevDir, err := os.Getwd()
	if err != nil {
		fmt.Printf("  [FAIL] project dir: cannot get working directory: %v\n", err)
		return 1
	}
	if err := os.Chdir(abs); err != nil {
		fmt.Printf("  [FAIL] project dir: cannot chdir to %s: %v\n", abs, err)
		return 1
	}
	defer os.Chdir(prevDir)

	var results []checkResult
	checks := []doctorCheck{
		checkGoVersion,
		checkGovexBinary,
		checkAppGox,
		checkGoMod,
	}
	for _, check := range checks {
		results = append(results, check())
	}

	hasFail := false
	for _, r := range results {
		tag := "[OK]"
		switch r.status {
		case statusWarn:
			tag = "[WARN]"
		case statusFail:
			tag = "[FAIL]"
			hasFail = true
		}
		fmt.Printf("  %s %s\n", tag, r.label)
	}

	if hasFail {
		return 1
	}
	return 0
}

func checkGoVersion() checkResult {
	cmd := exec.Command("go", "version")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return checkResult{status: statusFail, label: "go version: FAIL - go not found on PATH (install Go and ensure it is on PATH)"}
	}
	verStr := strings.TrimSpace(out.String())
	if verStr == "" {
		return checkResult{status: statusFail, label: "go version: FAIL - empty output (check your Go installation)"}
	}
	fields := strings.Fields(verStr)
	ver := ""
	for _, f := range fields {
		if strings.HasPrefix(f, "go") && len(f) > 2 && f[2] >= '0' && f[2] <= '9' {
			ver = strings.TrimPrefix(f, "go")
			break
		}
	}
	if ver == "" {
		return checkResult{status: statusWarn, label: fmt.Sprintf("go version: WARN - cannot parse version from %q", verStr)}
	}
	var major, minor int
	if _, err := fmt.Sscanf(ver, "%d.%d", &major, &minor); err != nil {
		return checkResult{status: statusWarn, label: fmt.Sprintf("go version: WARN - cannot parse %q (%s)", ver, verStr)}
	}
	if major < 1 || (major == 1 && minor < 22) {
		return checkResult{status: statusFail, label: fmt.Sprintf("go version: FAIL - %s (minimum %s required; upgrade Go)", verStr, minGoVersion)}
	}
	return checkResult{status: statusOK, label: fmt.Sprintf("go version: %s", verStr)}
}

func checkGovexBinary() checkResult {
	cmd := exec.Command("govex", "version")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return checkResult{status: statusWarn, label: "govex binary: WARN - govex not found on PATH (run `go install ./cmd/govex`)"}
	}
	verStr := strings.TrimSpace(out.String())
	if verStr == "" {
		return checkResult{status: statusWarn, label: "govex binary: WARN - empty version output (reinstall with `go install ./cmd/govex`)"}
	}
	return checkResult{status: statusOK, label: fmt.Sprintf("govex binary: %s", verStr)}
}

func checkAppGox() checkResult {
	projectDir, err := filepath.Abs(".")
	if err != nil {
		return checkResult{status: statusFail, label: "_app.gox: FAIL - cannot determine project dir"}
	}

	appGoxPath := filepath.Join(projectDir, "_app.gox")
	if data, err := readFile(appGoxPath); err == nil {
		content := string(data)
		if strings.HasPrefix(content, "mod") {
			return checkResult{status: statusOK, label: fmt.Sprintf("_app.gox: %s exists and looks valid", appGoxPath)}
		}
		return checkResult{status: statusFail, label: fmt.Sprintf("_app.gox: FAIL - %s exists but does not start with 'mod'", appGoxPath)}
	}

	appGoxAlt := filepath.Join(projectDir, "App.gox")
	if data, err := readFile(appGoxAlt); err == nil {
		content := string(data)
		if strings.HasPrefix(content, "mod") {
			return checkResult{status: statusOK, label: fmt.Sprintf("App.gox: %s exists and looks valid", appGoxAlt)}
		}
		return checkResult{status: statusFail, label: fmt.Sprintf("App.gox: FAIL - %s exists but does not start with 'mod'", appGoxAlt)}
	}

	return checkResult{status: statusFail, label: "_app.gox: FAIL - no _app.gox or App.gox found in project root (create an entry component)"}
}

func checkGoMod() checkResult {
	projectDir, err := filepath.Abs(".")
	if err != nil {
		return checkResult{status: statusFail, label: "go.mod: FAIL - cannot determine project dir"}
	}

	modPath := filepath.Join(projectDir, "go.mod")
	if data, err := readFile(modPath); err == nil {
		text := string(data)
		hasModule := false
		hasGo := false
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "module ") {
				hasModule = true
			}
			if strings.HasPrefix(trimmed, "go ") {
				hasGo = true
			}
		}
		if hasModule && hasGo {
			return checkResult{status: statusOK, label: fmt.Sprintf("go.mod: %s valid", modPath)}
		}
		return checkResult{status: statusFail, label: fmt.Sprintf("go.mod: FAIL - %s exists but appears malformed (needs `module` and `go` lines)", modPath)}
	}

	modGoxPath := filepath.Join(projectDir, "_mod.gox")
	if _, err := readFile(modGoxPath); err == nil {
		return checkResult{status: statusOK, label: "_mod.gox: exists (go.mod not required for simple projects)"}
	}

	return checkResult{status: statusFail, label: "go.mod: FAIL - no go.mod or _mod.gox found in project root (run `go mod init` or add _mod.gox)"}
}

func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
