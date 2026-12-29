package main

import (
	"fmt"
	"os"

	"github.com/kernpilot/kubehz-storage-helper/spacestorage"
)

func main() {
	if len(os.Args) != 4 || os.Args[1] != "helper" {
		fmt.Fprintln(os.Stderr, "usage: space-storage helper mkdir|rm|rmdir|list <pvc-uid>")
		os.Exit(2)
	}
	if err := spacestorage.RunHelper(os.Args[2], os.Args[3], spacestorage.HelperRoot, "/dev/termination-log"); err != nil {
		fmt.Fprintln(os.Stderr, "space-storage helper:", err)
		os.Exit(1)
	}
}
