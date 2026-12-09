package main

import (
	"fmt"
	"io"
	"os"
)

// Read at most limit+1 bytes. Reject oversized files rather than parsing a
// truncated JSON document. Preserve os.IsNotExist for the settings policies.
func readBoundedFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("invalid or oversized settings file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("oversized settings file")
	}
	return b, nil
}
