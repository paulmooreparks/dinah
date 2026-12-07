package places

import "golang.org/x/sys/windows"

// longPath expands the short (8.3) names in the existing path p, since the
// temporary folder is often given by one. If the call fails, p is returned.
// https://learn.microsoft.com/windows/win32/api/fileapi/nf-fileapi-getlongpathnamew
func longPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	n, err := windows.GetLongPathName(in, nil, 0)
	if err != nil || n == 0 {
		return p
	}
	out := make([]uint16, n)
	n, err = windows.GetLongPathName(in, &out[0], n)
	if err != nil || n == 0 || int(n) > len(out) {
		return p
	}
	return windows.UTF16ToString(out[:n])
}
