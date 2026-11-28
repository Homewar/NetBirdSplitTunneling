package driver

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

func TestRegisteredKernelImage(t *testing.T) {
	const expected = `C:\Windows\System32\drivers\NBSTSplitDriver.sys`
	for _, path := range []string{expected, `\??\C:\Windows\system32\drivers\NBSTSplitDriver.sys`} {
		got, err := registeredImage(path, expected)
		if err != nil || got != expected {
			t.Fatalf("%q: got %q, %v", path, got, err)
		}
	}
	for _, path := range []string{`\??\D:\Windows\System32\drivers\NBSTSplitDriver.sys`, `\??\UNC\host\share\NBSTSplitDriver.sys`, expected + " --arg", expected + ":stream"} {
		if _, err := registeredImage(path, expected); err == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	if _, err := verifyRegistration(mgr.Config{ServiceType: windows.SERVICE_WIN32_OWN_PROCESS, StartType: mgr.StartManual}); err == nil {
		t.Fatal("accepted a user-mode service")
	}
}

func TestDriverStartErrorPreservesErrorCode(t *testing.T) {
	if err := driverStartError(windows.ERROR_ALREADY_EXISTS); !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		t.Fatal(err)
	}
}
