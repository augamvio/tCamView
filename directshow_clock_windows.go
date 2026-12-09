//go:build windows

package main

import "fmt"

// dshowDisableGraphReferenceClock disables the graph's synchronization clock. The IMediaFilter interface derives from IPersist; SetSyncSource is
// vtable entry 8. Must be called on the same COM-initialized camera thread
// that owns the DirectShow filter graph, BEFORE IMediaControl.Run.
// This is used only for the OBS Virtual Camera DirectShow backend.
func dshowDisableGraphReferenceClock(graph uintptr) error {
	if graph == 0 {
		return fmt.Errorf("DirectShow graph is nil")
	}
	filter, err := dshowQI(graph, &iidIMediaFilter)
	if err != nil {
		return fmt.Errorf("QueryInterface(IMediaFilter): %w", err)
	}
	defer comRelease(filter)
	// IMediaFilter::SetSyncSource(NULL) is supported by the DirectShow API.
	if err := hresult(comCall(filter, 8, 0)); err != nil {
		return fmt.Errorf("IMediaFilter.SetSyncSource(NULL): %w", err)
	}
	return nil
}
