package main

// sameCameraSource identifies a running stream across reordered menu scans.
// Without IDs, fail closed rather than guessing between same-name cameras.
func sameCameraSource(a, b cameraSource) bool {
	if a.directShow != b.directShow {
		return false
	}
	if a.id != "" || b.id != "" {
		return sameDeviceID(a.id, b.id)
	}
	return a.name == b.name && a.legacyIndex == b.legacyIndex && a.dshowIndex == b.dshowIndex
}
