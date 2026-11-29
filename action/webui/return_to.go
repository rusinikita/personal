package webui

import "strings"

// ReturnTo is where a POST form redirects on success: the posted return_to
// when it is a path of this app under /web/, otherwise fallback. Anything
// else (another host, //host, a relative path) is ignored, so the field
// can't send the user off-site.
func ReturnTo(raw, fallback string) string {
	if strings.HasPrefix(raw, "/web/") && !strings.ContainsAny(raw, "\\\r\n") {
		return raw
	}
	return fallback
}
