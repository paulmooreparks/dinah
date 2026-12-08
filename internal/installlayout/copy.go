package installlayout

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func sortEntries(e []Entry) {
	sort.Slice(e, func(i, j int) bool { return e[i].Path < e[j].Path })
}

// newCopier returns the primitive that copies one item. A macOS bundle is
// copied with ditto, Apple's documented tool for copying a bundle with its
// extended attributes and resource data intact, when the program runs on a Mac
// and the layout is the Mac's. Everywhere else the copy is the portable one
// below, which keeps links and permission bits.
func newCopier(goos string) func(src, dst string) error {
	if goos == "darwin" && runtime.GOOS == "darwin" {
		return func(src, dst string) error {
			out, err := exec.Command("ditto", src, dst).CombinedOutput()
			if err != nil {
				return fmt.Errorf("ditto: %w: %s", err, out)
			}
			return nil
		}
	}
	return copyTree
}

// newSignatureCheck returns the check of a bundle's signature, which exists
// only on a Mac. codesign --verify with --deep and --strict is the documented
// check, and it fails for a bundle whose files no longer match its signature.
func newSignatureCheck(goos string) func(path string) error {
	if goos == "darwin" && runtime.GOOS == "darwin" {
		return func(path string) error {
			out, err := exec.Command("codesign", "--verify", "--deep", "--strict", path).CombinedOutput()
			if err != nil {
				return fmt.Errorf("codesign: %w: %s", err, out)
			}
			return nil
		}
	}
	return nil
}

// copyTree copies a file, a folder or a link from src to dst. A link is
// copied as a link and never followed, a file keeps its permission bits, and a
// folder keeps its mode. It does not copy extended attributes, which is why a
// macOS bundle uses ditto instead.
func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case info.IsDir():
		if err := os.MkdirAll(dst, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return os.Chmod(dst, info.Mode().Perm())
	case info.Mode().IsRegular():
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err = io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err = out.Close(); err != nil {
			return err
		}
		return os.Chmod(dst, info.Mode().Perm())
	default:
		return fmt.Errorf("%s is neither a file, a folder nor a link", src)
	}
}

// bundleExecutable reads CFBundleExecutable from a bundle's Info.plist.
func bundleExecutable(bundle string) (string, error) {
	return plistString(bundle, "CFBundleExecutable")
}

// plistString reads one string value from a bundle's Info.plist by its key. It
// reads the XML form of a property list, which is the form the bundle's build
// writes; a binary property list is reported as an error rather than guessed.
// The value must be a plain name, so it can be used as a file or folder name.
func plistString(bundle, want string) (string, error) {
	f, err := os.Open(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	var key string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("Info.plist has no %s, or is not an XML property list", want)
		}
		if err != nil {
			return "", fmt.Errorf("Info.plist is not an XML property list: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var text string
		switch start.Name.Local {
		case "key", "string":
			if err := dec.DecodeElement(&text, &start); err != nil {
				return "", err
			}
		default:
			continue
		}
		if start.Name.Local == "key" {
			key = text
			continue
		}
		if key == want {
			if text == "" || filepath.Base(text) != text || strings.ContainsAny(text, `/\:`) {
				return "", fmt.Errorf("%s is not a plain name", want)
			}
			return text, nil
		}
		key = ""
	}
}
