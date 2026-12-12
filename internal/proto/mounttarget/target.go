// Package mounttarget defines the guest paths reserved from Allocation image and Secret mounts.
package mounttarget

import (
	"path"
	"strings"
)

var imageRoots = [...]string{
	"/bin", "/dev", "/etc", "/lib", "/lib64", "/mnt", "/proc", "/run", "/sbin", "/sys", "/usr",
}

var secretPaths = [...]string{
	"/bin", "/boot", "/dev", "/lib", "/lib64", "/proc", "/sbin", "/sys", "/usr", "/run/axern", "/var/run/axern",
	"/etc/group", "/etc/gshadow", "/etc/hostname", "/etc/hosts", "/etc/ld.so.preload", "/etc/passwd", "/etc/resolv.conf", "/etc/shadow",
}

// ProtectedForImage reports whether an image mount would cover the root or a reserved system path.
func ProtectedForImage(target string) bool {
	return target == "/" || overlapsAny(target, imageRoots[:])
}

// ProtectedForSecretFile reports whether a Secret file would overlap a reserved system path.
func ProtectedForSecretFile(target string) bool {
	return overlapsAny(target, secretPaths[:])
}

func overlapsAny(target string, protected []string) bool {
	for _, other := range protected {
		if Overlaps(target, other) {
			return true
		}
	}
	return false
}

// Overlaps checks equal or nested mount targets. The root filesystem overlaps
// only itself so it can host mounts below it.
func Overlaps(a, b string) bool {
	a = path.Clean(a)
	b = path.Clean(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
