package main

// shouldPersistSettings expresses the normal-exit policy for the shared
// settings file. A pasted clipboard image is a temporary working mode:
// exiting while it is visible must not replace the user's camera layout.
// Reset to Defaults takes precedence and is already saved immediately.
func shouldPersistSettings(primary, resetPending, alreadySaved, clipboardMode bool) bool {
	return primary && !resetPending && !alreadySaved && !clipboardMode
}
