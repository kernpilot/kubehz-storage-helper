package spacestorage

import "regexp"

const HelperRoot = "/data"

// The four helper operations. Each is one fixed argument vector:
//
//	/space-storage helper mkdir <pvc-uid>
//	/space-storage helper rm <pvc-uid>
//	/space-storage helper rmdir <pvc-uid>
//	/space-storage helper list <pvc-uid>
//
// For list, the UID is the start key: the helper reports the names after it.
const (
	OpMkdir = "mkdir"
	OpRm    = "rm"
	OpRmdir = "rmdir"
	OpList  = "list"
)

// ListStart is the start key of the first list of a sweep. Each UID sorts
// after it.
const ListStart = "00000000-0000-0000-0000-000000000000"

// ListMax is the number of names that one list helper reports. 100 names of
// 36 bytes and their line breaks stay below the 4096-byte bound of a
// termination message.
const ListMax = 100

// ListMore is the last line of a list that stopped at ListMax names.
const ListMore = "more"

// uidPattern is the form of a Kubernetes UID: lower-case hex in 8-4-4-4-12.
// Each name that the helper touches and each name in a list has this form.
var uidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidUID reports whether s has the form of a Kubernetes UID.
func ValidUID(s string) bool { return uidPattern.MatchString(s) }
