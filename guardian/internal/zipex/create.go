// Package zipex is Guardian's zip engine. Archives are created
// deterministically (sorted by caller, fixed timestamps) and streamed, and
// extraction is hardened against traversal, symlinks and device files.
package zipex

import (
	"archive/zip"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

// fixedTime makes archives byte-for-byte reproducible for equal content.
var fixedTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Entry is one file to place in an archive.
type Entry struct {
	Name    string // slash-separated path inside the archive
	AbsPath string // file on disk
	Mode    uint32 // permission bits
	Hash    string // optional expected digest; mismatch aborts creation
}

// Create writes entries to w in the given order. Files are streamed, never
// buffered whole. If an entry has a Hash and the file changed since it was
// hashed, Create fails with ErrIntegrityMismatch.
func Create(w io.Writer, entries []Entry) error {
	zw := zip.NewWriter(w)
	for _, e := range entries {
		if err := addFile(zw, e); err != nil {
			_ = zw.Close()
			return err
		}
	}
	return zw.Close()
}

func addFile(zw *zip.Writer, e Entry) error {
	f, err := os.Open(e.AbsPath)
	if err != nil {
		return err
	}
	defer f.Close()

	hdr := &zip.FileHeader{Name: e.Name, Method: zip.Deflate, Modified: fixedTime}
	hdr.SetMode(fs.FileMode(e.Mode) & fs.ModePerm)
	dst, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	hw := hashing.NewWriter()
	if _, err := io.Copy(io.MultiWriter(dst, hw), f); err != nil {
		return err
	}
	if e.Hash != "" && hw.Sum() != e.Hash {
		return gerr.Wrap(gerr.ErrIntegrityMismatch, "%s changed while it was being archived", e.Name)
	}
	return nil
}
