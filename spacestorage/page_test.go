package spacestorage

import "fmt"

func pageNames(from, n int) []string {
	out := make([]string, 0, n)
	for i := from; i < from+n; i++ {
		out = append(out, fmt.Sprintf("1a1b2c3d-0000-4000-8000-%012x", i))
	}
	return out
}
