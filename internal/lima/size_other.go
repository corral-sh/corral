//go:build !darwin && !linux

package lima

import "os"

// AllocatedSize returns the size of a file.
func AllocatedSize(info os.FileInfo) int64 { return info.Size() }
