package spacestorage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// RunHelper does one helper operation on the node: op on root/<key>. root is
// HelperRoot in a helper pod (a test passes a temporary directory). termLog
// is the termination message file of the container (/dev/termination-log in
// a pod); only OpList writes to it.
//
// Each operation is idempotent, so the provisioner can run it again after a
// crash. Each refuses a key that is not a UID, and none of them follows a
// symbolic link at root/<key>.
func RunHelper(op, key, root, termLog string) error {
	if !ValidUID(key) {
		return fmt.Errorf("the key %q is not a UID", key)
	}
	dir := filepath.Join(root, key)
	switch op {
	case OpMkdir:
		return helperMkdir(dir)
	case OpRm:
		// os.RemoveAll removes a symbolic link at dir itself and does not
		// follow the links below it.
		return os.RemoveAll(dir)
	case OpRmdir:
		return helperRmdir(dir)
	case OpList:
		return helperList(root, key, termLog)
	}
	return fmt.Errorf("the operation %q is not one of %s, %s, %s, %s", op, OpMkdir, OpRm, OpRmdir, OpList)
}

// helperMkdir makes dir with mode 0777, as `mkdir -m 0777 -p` does: any
// container UID can write in it. An existing directory gets the mode again.
//
// It opens dir with O_NOFOLLOW and O_DIRECTORY, and changes the mode through
// that descriptor (fchmod). A symbolic link or a file at dir gives an error,
// and a link that replaces the directory after the open changes nothing:
// the mode goes to the directory that was opened, never to a link target.
func helperMkdir(dir string) error {
	err := os.Mkdir(dir, 0o777)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	// A close error of a descriptor that was only read changes nothing.
	defer func() { _ = syscall.Close(fd) }()
	beforeModeChange(dir)
	// The process umask removes bits from the mode of Mkdir.
	if err := syscall.Fchmod(fd, 0o777); err != nil {
		return &fs.PathError{Op: "fchmod", Path: dir, Err: err}
	}
	return nil
}

// beforeModeChange runs between the check of dir and the change of its mode.
// A test replaces it to swap the path for a link at that point.
var beforeModeChange = func(string) {}

// helperRmdir removes dir only if it is an empty directory. rmdir(2) refuses
// a directory that holds an entry, and a file. A missing dir is no error.
func helperRmdir(dir string) error {
	err := syscall.Rmdir(dir)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return &fs.PathError{Op: "rmdir", Path: dir, Err: err}
}

// helperList writes to termLog the names of the directories in root that
// have the form of a UID and sort after start, at most ListMax of them, one
// per line. If more names follow, the last line is ListMore.
func helperList(root, start, termLog string) error {
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && ValidUID(e.Name()) && e.Name() > start {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	more := len(names) > ListMax
	if more {
		names = names[:ListMax]
	}
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n + "\n")
	}
	if more {
		b.WriteString(ListMore + "\n")
	}
	return os.WriteFile(termLog, []byte(b.String()), 0o644)
}

// ParseList reads the page of a list helper whose start key is start: its
// termination message. The message comes from the pod status, which a tenant
// with root on the node can write. So ParseList takes only a page that
// helperList can write: each line a UID, the UIDs in strictly ascending
// order after start (no name twice), at most ListMax of them, and ListMore
// only as the last line after exactly ListMax names. For any other page it
// returns an error and no name. Even the names of a page that it takes are
// only candidates: only rmdir acts on them.
func ParseList(msg, start string) (names []string, more bool, err error) {
	lines := strings.Split(msg, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	last := start
	for i, line := range lines {
		switch {
		case line == ListMore && i == len(lines)-1 && len(names) == ListMax:
			more = true
		case !ValidUID(line):
			return nil, false, fmt.Errorf("line %d of the list is not a UID", i+1)
		case line <= last:
			return nil, false, fmt.Errorf("line %d of the list does not sort after %s", i+1, last)
		case len(names) == ListMax:
			return nil, false, fmt.Errorf("the list has more than %d names", ListMax)
		default:
			names = append(names, line)
			last = line
		}
	}
	return names, more, nil
}
