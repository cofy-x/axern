package localbundle

import (
	_ "embed"
	"strings"
)

// imageLock is injected into release binaries as semicolon-separated
// KEY=image@sha256 entries. Development binaries deliberately fall back to
// version tags so source-built images remain usable.
var imageLock string

// Compose is the canonical local deployment bundled into every axern binary.
//
//go:embed assets/compose.yaml
var Compose []byte

//go:embed assets/images.list
var imageInventory string

func ImageReferences(version string) map[string]string {
	tag := "v" + strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "dev" || strings.TrimSpace(version) == "" {
		tag = "dev"
	}
	registry := "ghcr.io/cofy-x/axern/"
	values := make(map[string]string)
	for entry := range strings.FieldsSeq(imageInventory) {
		key, name, _ := strings.Cut(entry, "=")
		values[key] = registry + name + ":" + tag
	}
	for _, entry := range strings.Split(imageLock, ";") {
		key, value, ok := strings.Cut(entry, "=")
		if ok && values[key] != "" && strings.Contains(value, "@sha256:") {
			values[key] = value
		}
	}
	return values
}
