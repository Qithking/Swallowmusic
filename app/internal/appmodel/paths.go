package appmodel

import "net/url"

// DroppedPaths 把 OnFileDrop 的 file: URL 转成绝对路径（V2 的验收物）。
func DroppedPaths(uris []string) []string {
	out := make([]string, 0, len(uris))
	for _, u := range uris {
		parsed, err := url.Parse(u)
		if err == nil && parsed.Scheme == "file" {
			p, err := url.PathUnescape(parsed.Path)
			if err == nil && p != "" {
				out = append(out, p)
				continue
			}
		}
		out = append(out, u) // web 的 blob: 等原样显示
	}
	return out
}
