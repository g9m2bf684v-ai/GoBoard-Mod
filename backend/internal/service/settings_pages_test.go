package service

import "testing"

// /devices is a real user-site page, so it must return 200 rather than the SPA
// fallback 404 and must not be selectable as the subscription path.
func TestDevicesIsReservedUserPage(t *testing.T) {
	if !IsUserPage("devices") {
		t.Fatal("devices is not listed as a user page")
	}
	if !reservedPath("devices") || !reservedPath("Devices") {
		t.Fatal("devices must be reserved from subscription/admin paths")
	}
}

func TestDownloadIsReservedUserPage(t *testing.T) {
	if !IsUserPage("download") {
		t.Fatal("download is not listed as a user page")
	}
	if !reservedPath("download") || !reservedPath("Download") {
		t.Fatal("download must be reserved from subscription/admin paths")
	}
}
