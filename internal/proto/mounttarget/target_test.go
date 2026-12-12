package mounttarget

import (
	"path"
	"strings"
	"testing"

	axern "github.com/cofy-x/axern/sdk/go"
)

// The independently distributed Go SDK preflights image targets in NewSandbox.
func FuzzSDKImageMountTargets(f *testing.F) {
	f.Add("/")
	f.Add("/opt/tools")
	for _, root := range imageRoots {
		f.Add(root)
		f.Add(root + "/tools")
		f.Add(root + "-tools")
	}
	f.Fuzz(func(t *testing.T, target string) {
		// Both service validators check syntax and normalize before checking protected paths.
		if !path.IsAbs(target) || path.Clean(target) != target || strings.TrimSpace(target) != target {
			t.Skip()
		}
		_, err := axern.NewSandbox(axern.SandboxOptions{
			Client: &axern.Client{},
			Image:  "example/workload:v1",
			ImageMounts: []axern.ImageMount{
				{Image: "example/tools:v1", Target: target},
			},
		})
		if err != nil && !axern.IsValidation(err) {
			t.Fatalf("SDK image mount validation: %v", err)
		}
		if protected := ProtectedForImage(target); protected != (err != nil) {
			t.Fatalf("target %q: service protected = %t, SDK error = %v", target, protected, err)
		}
	})
}
