//go:build !darwin

package update

// Origin: временные копии бывают только на Mac.
func Origin(bundle string) string { return bundle }
