// Package fakedist is an in-memory Node.js distribution server for tests.
// Its "node" is a shell script that prints its version, so tests can prove
// which runtime was put on PATH. Unix only.
package fakedist

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
)

// Server serves index.json, SHASUMS256.txt and one tarball for Version.
type Server struct {
	*httptest.Server
	Version string
}

// New starts a server offering node-v<version> for the current platform.
func New(version string) *Server {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	osName, key := runtime.GOOS, ""
	switch runtime.GOOS {
	case "darwin":
		key = "osx-" + arch + "-tar"
	default:
		key = runtime.GOOS + "-" + arch
	}
	file := fmt.Sprintf("node-v%s-%s-%s.tar.gz", version, osName, arch)
	top := fmt.Sprintf("node-v%s-%s-%s/", version, osName, arch)

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := "#!/bin/sh\necho fake-node-v" + version + "\n"
	_ = tw.WriteHeader(&tar.Header{Name: top + "bin/node", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(body))
	_ = tw.Close()
	_ = gz.Close()
	data := buf.Bytes()
	sum := sha256.Sum256(data)

	s := &Server{Version: version}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			fmt.Fprintf(w, `[{"version":"v%s","lts":"Test","files":["%s"]}]`, version, key)
		case "/v" + version + "/SHASUMS256.txt":
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), file)
		case "/v" + version + "/" + file:
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	return s
}
