// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// SafariDroid kiosk: Safari is the only app. Every other app bundle is moved aside
// (never deleted) into /private/var/idroid/kiosk-hidden, so LaunchServices does not
// register it, SpringBoard shows no icon for it, and it cannot be opened. The guest
// daemon (guest/installer) is the second layer: it kills any non-Safari app process
// that still gets started and reopens Safari.
//
// This runs from `fwprep job`, which the Android app runs before every boot, and from
// `fwprep data` on a fresh install. That is the update path: installing a newer APK
// over the old one (same package, same signing key) keeps the downloaded firmware and
// the prepared root, and the first boot after the update hides the other apps in the
// existing root. Nothing is re-downloaded and no user data is touched: app data
// containers stay where they are, only bundles move, and moving them back restores
// the apps.
//
// Kept in place, besides Safari itself:
//   - auth/payment/web-auth sheets Safari presents (CoreAuthUI, PassbookUIService,
//     WebSheet, SharingViewService): killing or hiding them would break passkeys,
//     Apple Pay and OAuth inside Safari.
//   - Files and Photos: Safari's document/photo pickers are their extensions.
//     Their main apps are still unusable: the guest daemon kills their processes.
//   - iDroid's own invisible clipboard helper (dev.idroid.install / .clip).
//
// SpringBoard (Home Screen, Control Center, Notification Center, iOS keyboard) is
// not an /Applications app and is never touched, nor are daemons, frameworks,
// WebKit's XPC services or app extensions of the kept bundles.
var kioskKeepBundleIDs = map[string]bool{
	"com.apple.mobilesafari":      true,
	"com.apple.springboard":       true,
	"com.apple.CoreAuthUI":        true,
	"com.apple.PassbookUIService": true,
	"com.apple.WebSheet":          true,
	"com.apple.SharingViewService": true,
	"com.apple.AuthenticationServicesAgent": true,
	"com.apple.QuickLookUIService":          true,
	"com.apple.DocumentManagerUIService":    true,
	"com.apple.PhotosUIService":             true,
	"com.apple.SafariViewService":           true,
	"com.apple.DocumentsApp":      true, // Files: document picker extension
	"com.apple.mobileslideshow":   true, // Photos: photo picker extension
	"dev.idroid.install":          true, // invisible clipboard helper
	"dev.idroid.clip":             true,
}

const kioskHiddenDir = "private/var/idroid/kiosk-hidden"

// safariKiosk hides every app bundle that is not on the keep list. Idempotent:
// a root already in kiosk mode has nothing left to move. A bundle whose Info.plist
// cannot be read is left in place (the guest daemon still kills its process):
// hiding the wrong thing must never stop the boot.
func safariKiosk(root string) error {
	if isMac(root) || isWatch(root) {
		return nil // SafariDroid is the phone system only
	}
	hidden := filepath.Join(root, kioskHiddenDir)
	moved := 0
	hide := func(src, dst string) {
		if err := moveReplace(src, dst); err != nil {
			fmt.Fprintf(os.Stderr, "fwprep: kiosk: cannot hide %s: %v\n", src, err)
			return
		}
		moved++
	}
	keep := func(appDir string) bool {
		id, err := appBundleID(appDir)
		return err != nil || kioskKeepBundleIDs[id]
	}
	// Built-in apps, staged removable apps not yet in containers, and jailbreak apps.
	for _, dir := range []struct{ src, dst string }{
		{filepath.Join(root, "Applications"), filepath.Join(hidden, "Applications")},
		{filepath.Join(root, "private/var/staged_system_apps"), filepath.Join(hidden, "staged_system_apps")},
		{filepath.Join(root, "private/var/jb/Applications"), filepath.Join(hidden, "jb-Applications")},
	} {
		entries, err := os.ReadDir(dir.src)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || filepath.Ext(e.Name()) != ".app" {
				continue
			}
			src := filepath.Join(dir.src, e.Name())
			if !keep(src) {
				hide(src, filepath.Join(dir.dst, e.Name()))
			}
		}
	}
	// Removable system apps and user-installed apps live in bundle containers:
	// move the whole container (bundle + its metadata), keep the data container.
	bundles := filepath.Join(root, "private/var/containers/Bundle/Application")
	if entries, err := os.ReadDir(bundles); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(bundles, e.Name())
			apps, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, a := range apps {
				if !a.IsDir() || filepath.Ext(a.Name()) != ".app" {
					continue
				}
				if !keep(filepath.Join(dir, a.Name())) {
					hide(dir, filepath.Join(hidden, "containers", e.Name()))
				}
				break // one app per bundle container
			}
		}
	}
	if moved > 0 {
		fmt.Fprintf(os.Stderr, "fwprep: kiosk: hid %d app bundles (Safari only)\n", moved)
		clearLaunchServicesCaches(root)
	}
	return nil
}
