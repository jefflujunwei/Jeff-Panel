package global

import (
	"os"
	"strings"
)

const (
	AppDisplayName      = "爱茉莉"
	AppBrandName        = "Jeff-Board"
	AppRepo             = "jefflujunwei/Jeff-Panel"
	AppBinaryName       = "jeff-board"
	AppExtensionZipName = "jeff-board-extension.zip"
)

// LookupEnvFirst returns the first non-empty trimmed value among the given env keys.
func LookupEnvFirst(keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}
