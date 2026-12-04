package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

var nonKey = regexp.MustCompile(`[^A-Za-z0-9]+`)

// serverKey turns a server URL into a safe file name.
func serverKey(serverURL string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(serverURL), "https://"), "http://")
	return strings.Trim(nonKey.ReplaceAllString(s, "_"), "_")
}

// Credentials are the stored login for one server. The token is a secret.
type Credentials struct {
	Token     string    `json:"token"`
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expires_at"`
}

func credPath(home, serverURL string) string {
	return filepath.Join(home, "credentials", serverKey(serverURL)+".json")
}

// LoadCredentials returns stored credentials, or ErrAuthenticationRequired.
func LoadCredentials(home, serverURL string) (Credentials, error) {
	data, err := os.ReadFile(credPath(home, serverURL))
	if os.IsNotExist(err) {
		return Credentials{}, gerr.Wrap(gerr.ErrAuthenticationRequired, "run `gdrn login`")
	}
	if err != nil {
		return Credentials{}, err
	}
	var c Credentials
	if err := json.Unmarshal(data, &c); err != nil || c.Token == "" {
		return Credentials{}, gerr.Wrap(gerr.ErrAuthenticationRequired, "stored credentials are unreadable; run `gdrn login`")
	}
	return c, nil
}

// SaveCredentials stores credentials with owner-only permissions.
func SaveCredentials(home, serverURL string, c Credentials) error {
	return writePrivate(credPath(home, serverURL), c)
}

// DeleteCredentials removes stored credentials.
func DeleteCredentials(home, serverURL string) error {
	err := os.Remove(credPath(home, serverURL))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

type machineFile struct {
	MachineID string `json:"machine_id"`
}

func machinePath(home, serverURL string) string {
	return filepath.Join(home, "machines", serverKey(serverURL)+".json")
}

// LoadMachineID returns the registered machine id for a server, or "".
func LoadMachineID(home, serverURL string) string {
	data, err := os.ReadFile(machinePath(home, serverURL))
	if err != nil {
		return ""
	}
	var m machineFile
	_ = json.Unmarshal(data, &m)
	return m.MachineID
}

// SaveMachineID remembers the machine id for a server.
func SaveMachineID(home, serverURL, id string) error {
	return writePrivate(machinePath(home, serverURL), machineFile{MachineID: id})
}

func writePrivate(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
