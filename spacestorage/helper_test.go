package spacestorage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	uidA = "0a1b2c3d-0000-4000-8000-00000000000a"
	uidB = "0a1b2c3d-0000-4000-8000-00000000000b"
	uidC = "0a1b2c3d-0000-4000-8000-00000000000c"
)

func helperRoot(t *testing.T) (root, termLog string) {
	t.Helper()
	d := t.TempDir()
	root = filepath.Join(d, "data")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(d, "termination-log")
}

// mkdir makes a directory that any container UID can write, also under a
// restrictive umask, and a second run changes nothing.
func TestHelperMkdirMakesAWorldWritableDirectory(t *testing.T) {
	root, term := helperRoot(t)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for range 2 {
		if err := RunHelper(OpMkdir, uidA, root, term); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		fi, err := os.Lstat(filepath.Join(root, uidA))
		if err != nil {
			t.Fatal(err)
		}
		if !fi.IsDir() || fi.Mode().Perm() != 0o777 {
			t.Fatalf("mode = %v, want a directory with 0777", fi.Mode())
		}
	}
}

// mkdir does not follow a link or replace a file at the path of the volume.
func TestHelperMkdirRefusesALinkOrAFile(t *testing.T) {
	root, term := helperRoot(t)
	outside := t.TempDir()
	if err := os.Chmod(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, uidA)); err != nil {
		t.Fatal(err)
	}
	if err := RunHelper(OpMkdir, uidA, root, term); err == nil {
		t.Fatal("mkdir over a link: no error")
	}
	if fi, _ := os.Stat(outside); fi.Mode().Perm() != 0o700 {
		t.Fatalf("the link target changed its mode to %v", fi.Mode().Perm())
	}
	if err := os.WriteFile(filepath.Join(root, uidB), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunHelper(OpMkdir, uidB, root, term); err == nil {
		t.Fatal("mkdir over a file: no error")
	}
}

// A link that replaces the directory between its check and the change of its
// mode does not pass the mode to its target.
func TestHelperMkdirDoesNotFollowASwappedLink(t *testing.T) {
	root, term := helperRoot(t)
	outside := t.TempDir()
	if err := os.Chmod(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, uidA)
	// Under this umask, only the change of the mode gives 0777.
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	swapped := false
	beforeModeChange = func(d string) {
		if d != dir || swapped {
			return
		}
		swapped = true
		if err := os.Rename(dir, dir+".moved"); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(outside, dir); err != nil {
			t.Error(err)
		}
	}
	defer func() { beforeModeChange = func(string) {} }()
	if err := RunHelper(OpMkdir, uidA, root, term); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if !swapped {
		t.Fatal("the test did not swap the directory")
	}
	fi, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("the link target has the mode %v, want 0700", fi.Mode().Perm())
	}
	// The mode went to the directory that the helper made and opened.
	if fi, err := os.Lstat(dir + ".moved"); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o777 {
		t.Fatalf("the moved directory: %v, %v, want a directory with 0777", fi, err)
	}
}

// rm removes the tree of the volume. A link in it is removed, and its
// target stays.
func TestHelperRmRemovesTheTreeAndNotALinkTarget(t *testing.T) {
	root, term := helperRoot(t)
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep")
	if err := os.WriteFile(keep, []byte("other data"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, uidA)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := RunHelper(OpRm, uidA, root, term); err != nil {
			t.Fatalf("rm: %v", err)
		}
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the volume directory is still there: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("rm followed the link: %v", err)
	}
}

// rmdir removes an empty directory only: a directory with data and a file
// stay.
func TestHelperRmdirRefusesADirectoryWithData(t *testing.T) {
	root, term := helperRoot(t)
	full := filepath.Join(root, uidA)
	if err := os.MkdirAll(full, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "data"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunHelper(OpRmdir, uidA, root, term); err == nil {
		t.Fatal("rmdir of a directory with data: no error")
	}
	if _, err := os.Stat(filepath.Join(full, "data")); err != nil {
		t.Fatalf("the data is gone: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, uidB), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunHelper(OpRmdir, uidB, root, term); err == nil {
		t.Fatal("rmdir of a file: no error")
	}
	empty := filepath.Join(root, uidC)
	if err := os.Mkdir(empty, 0o777); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := RunHelper(OpRmdir, uidC, root, term); err != nil {
			t.Fatalf("rmdir of an empty directory: %v", err)
		}
	}
	if _, err := os.Lstat(empty); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the empty directory is still there: %v", err)
	}
}

// list reports the directory names with the form of a UID after the start
// key, in order, at most ListMax of them, and "more" when it stopped there.
func TestHelperListReportsUIDNamesAfterTheStart(t *testing.T) {
	root, term := helperRoot(t)
	for _, n := range []string{uidA, uidB, uidC, "lost+found", "0A1B2C3D-0000-4000-8000-00000000000D"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	// A file with the form of a UID is not a volume.
	if err := os.WriteFile(filepath.Join(root, "0a1b2c3d-0000-4000-8000-00000000000e"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunHelper(OpList, ListStart, root, term); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, term); got != uidA+"\n"+uidB+"\n"+uidC+"\n" {
		t.Fatalf("list = %q", got)
	}
	if _, _, err := ParseList(readFile(t, term), ListStart); err != nil {
		t.Fatalf("the sweep refuses the page of the helper: %v", err)
	}
	if err := RunHelper(OpList, uidA, root, term); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, term); got != uidB+"\n"+uidC+"\n" {
		t.Fatalf("list after %s = %q", uidA, got)
	}
	if _, _, err := ParseList(readFile(t, term), uidA); err != nil {
		t.Fatalf("the sweep refuses the page of the helper after %s: %v", uidA, err)
	}

	many, _ := helperRoot(t)
	for i := range ListMax + 1 {
		n := "0a1b2c3d-0000-4000-8000-" + strings.Repeat("0", 9) + string(rune('a'+i/100)) + twoDigits(i%100)
		if err := os.Mkdir(filepath.Join(many, n), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunHelper(OpList, ListStart, many, term); err != nil {
		t.Fatal(err)
	}
	msg := readFile(t, term)
	names, more, err := ParseList(msg, ListStart)
	if err != nil || len(names) != ListMax || !more {
		t.Fatalf("a list of %d names: %d names, more = %v (%v)", ListMax+1, len(names), more, err)
	}
	if len(msg) > 4096 {
		t.Fatalf("the termination message has %d bytes, the bound is 4096", len(msg))
	}
}

func twoDigits(i int) string { return string(rune('0'+i/10)) + string(rune('0'+i%10)) }

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each operation refuses a key that is not a UID: no path outside the
// volume directory is reachable through the key.
func TestHelperRefusesAKeyThatIsNotAUID(t *testing.T) {
	root, term := helperRoot(t)
	for _, key := range []string{"", "..", "../etc", uidA + "/..", "/" + uidA, strings.ToUpper(uidA), uidA + "\n"} {
		for _, op := range []string{OpMkdir, OpRm, OpRmdir, OpList} {
			if err := RunHelper(op, key, root, term); err == nil {
				t.Errorf("%s %q: no error", op, key)
			}
		}
	}
	if err := RunHelper("chmod", uidA, root, term); err == nil {
		t.Error("an unknown operation: no error")
	}
}

// ParseList takes only a page that helperList can write. The page comes from
// the pod status, which a tenant's kubelet can write: any other page gives
// an error and no name.
func TestParseListTakesOnlyAPageThatTheHelperWrites(t *testing.T) {
	full := strings.Join(pageNames(1, ListMax), "\n") + "\n"
	for _, c := range []struct {
		name, msg, start string
		names            int
		more             bool
	}{
		{"empty", "", ListStart, 0, false},
		{"three names", uidA + "\n" + uidB + "\n" + uidC + "\n", ListStart, 3, false},
		{"no final line break", uidA + "\n" + uidB, ListStart, 2, false},
		{"after the start key", uidB + "\n" + uidC + "\n", uidA, 2, false},
		{"a full page", full + ListMore + "\n", ListStart, ListMax, true},
		{"a full page that is the end", full, ListStart, ListMax, false},
	} {
		names, more, err := ParseList(c.msg, c.start)
		if err != nil || len(names) != c.names || more != c.more {
			t.Errorf("%s: %d names, more = %v, err = %v; want %d names, more = %v", c.name, len(names), more, err, c.names, c.more)
		}
	}
	for _, c := range []struct{ name, msg, start string }{
		{"a path", "../../etc\n", ListStart},
		{"a path after the names", uidA + "\n/var/lib/kubelet\n", ListStart},
		{"a blank line", uidA + "\n\n" + uidB + "\n", ListStart},
		{"a space", " " + uidA + "\n", ListStart},
		{"upper case", strings.ToUpper(uidA) + "\n", ListStart},
		{"a name twice", uidA + "\n" + uidA + "\n", ListStart},
		{"descending", uidB + "\n" + uidA + "\n", ListStart},
		{"the start key", uidA + "\n" + uidB + "\n", uidA},
		{"before the start key", uidA + "\n" + uidC + "\n", uidB},
		{"more names than ListMax", strings.Join(pageNames(1, ListMax+1), "\n") + "\n", ListStart},
		{"more after a short page", uidA + "\n" + uidB + "\n" + ListMore + "\n", ListStart},
		{"more on an empty page", ListMore + "\n", ListStart},
		{"more before the last line", full + ListMore + "\n" + uidA + "\n", ListStart},
		{"more twice", full + ListMore + "\n" + ListMore + "\n", ListStart},
	} {
		if names, more, err := ParseList(c.msg, c.start); err == nil || names != nil || more {
			t.Errorf("%s: %d names, more = %v, err = %v; want an error and no name", c.name, len(names), more, err)
		}
	}
}
