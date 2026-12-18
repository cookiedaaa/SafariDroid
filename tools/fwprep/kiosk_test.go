// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// SafariDroid kiosk: every app but Safari (and the sheets/pickers Safari needs) is
// moved aside, in /Applications, staged apps and bundle containers alike; a second
// run (the next boot, or the first boot after an APK update) changes nothing.
func TestSafariKiosk(t *testing.T) {
	root := t.TempDir()
	apps := filepath.Join(root, "Applications")
	writeTestApp(t, filepath.Join(apps, "MobileSafari.app"), "com.apple.mobilesafari", "1")
	writeTestApp(t, filepath.Join(apps, "Preferences.app"), "com.apple.Preferences", "1")
	writeTestApp(t, filepath.Join(apps, "Camera.app"), "com.apple.camera", "1")
	writeTestApp(t, filepath.Join(apps, "Files.app"), "com.apple.DocumentsApp", "1")
	writeTestApp(t, filepath.Join(apps, "CoreAuthUI.app"), "com.apple.CoreAuthUI", "1")
	// A bundle whose Info.plist cannot be read is left for the guest daemon.
	if err := os.MkdirAll(filepath.Join(apps, "Broken.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(root, "private/var/staged_system_apps")
	writeTestApp(t, filepath.Join(staged, "Calculator.app"), "com.apple.calculator", "1")
	bundles := filepath.Join(root, "private/var/containers/Bundle/Application")
	writeTestApp(t, filepath.Join(bundles, "UUID1/Game.app"), "com.example.game", "1")
	writeTestApp(t, filepath.Join(bundles, "UUID2/Install.app"), "dev.idroid.install", "1")

	for run := 0; run < 2; run++ {
		if err := safariKiosk(root); err != nil {
			t.Fatalf("safariKiosk run %d: %v", run, err)
		}
	}
	hidden := filepath.Join(root, kioskHiddenDir)
	for _, p := range []string{
		filepath.Join(apps, "MobileSafari.app"),
		filepath.Join(apps, "Files.app"),
		filepath.Join(apps, "CoreAuthUI.app"),
		filepath.Join(apps, "Broken.app"),
		filepath.Join(bundles, "UUID2/Install.app"),
		filepath.Join(hidden, "Applications/Preferences.app"),
		filepath.Join(hidden, "Applications/Camera.app"),
		filepath.Join(hidden, "staged_system_apps/Calculator.app"),
		filepath.Join(hidden, "containers/UUID1/Game.app"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing %s: %v", p, err)
		}
	}
	for _, p := range []string{
		filepath.Join(apps, "Preferences.app"),
		filepath.Join(apps, "Camera.app"),
		filepath.Join(staged, "Calculator.app"),
		filepath.Join(bundles, "UUID1"),
	} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s still in place (err=%v)", p, err)
		}
	}
	// The kiosk daemon prune covers the hidden apps' services, not Safari's.
	disabled := map[string]bool{}
	for _, l := range disabledLabels(false) {
		disabled[l] = true
	}
	for _, l := range kioskDisabledLabels {
		if !disabled[l] {
			t.Errorf("%s not disabled", l)
		}
	}
	for _, l := range []string{"com.apple.sharingd", "com.apple.donotdisturbd",
		"com.apple.locationd", "com.apple.videocodecd", "com.apple.assistantd",
		"com.apple.chronod", "com.apple.mobileassetd"} {
		if disabled[l] {
			t.Errorf("%s disabled but Safari/Control Center needs it", l)
		}
	}
}
