package appmodel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ClockText 把时长写成 m:ss。
func ClockText(d time.Duration) string {
	total := int(d.Seconds())
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func BaseName(p string) string { return filepath.Base(p) }

func ShortHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, ok := strings.CutPrefix(p, home); ok {
			return "~" + rel
		}
	}
	return p
}
