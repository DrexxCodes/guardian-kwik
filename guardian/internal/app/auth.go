package app

import (
	"context"
	"os"
	"runtime"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// ConnectResult describes a successful connect.
type ConnectResult struct {
	Server  string `json:"server"`
	Version string `json:"server_version"`
}

// ConnectServer verifies the server answers and saves it as the default.
func (a *App) ConnectServer(ctx context.Context, address string) (*ConnectResult, error) {
	url, err := NormalizeServer(address)
	if err != nil {
		return nil, err
	}
	g, err := config.LoadGlobal(a.Home)
	if err != nil {
		return nil, err
	}
	h, err := a.NewClient(url, "", !g.TLSVerify).Health(ctx)
	if err != nil {
		return nil, err
	}
	g.Server = url
	if err := config.SaveGlobal(a.Home, g); err != nil {
		return nil, err
	}
	return &ConnectResult{Server: url, Version: h.Version}, nil
}

// LoginResult describes a successful login.
type LoginResult struct {
	Server    string `json:"server"`
	Username  string `json:"username"`
	MachineID string `json:"machine_id,omitempty"`
}

// Login authenticates, stores the token privately, and registers this machine.
func (a *App) Login(ctx context.Context, pc config.Project, username, password, machineName string) (*LoginResult, error) {
	c, err := a.Anonymous(pc)
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Login(ctx, models.LoginRequest{Username: username, Password: password})
	if err != nil {
		return nil, err
	}
	err = config.SaveCredentials(a.Home, c.URL, config.Credentials{Token: resp.Token, Username: resp.User.Username, ExpiresAt: resp.ExpiresAt})
	if err != nil {
		return nil, err
	}
	res := &LoginResult{Server: c.URL, Username: resp.User.Username}
	authed := a.NewClient(c.URL, resp.Token, c.Insecure)
	host, _ := os.Hostname()
	if machineName == "" {
		machineName = host
	}
	if machineName == "" {
		machineName = "unnamed-machine"
	}
	m, err := authed.RegisterMachine(ctx, models.RegisterMachineRequest{
		Name: machineName, Hostname: host, Platform: runtime.GOOS, Architecture: runtime.GOARCH, GuardianVersion: a.Version,
	})
	if err != nil {
		return res, err
	}
	res.MachineID = m.ID
	return res, config.SaveMachineID(a.Home, c.URL, m.ID)
}

// Logout revokes the token on the server (best effort) and deletes it locally.
func (a *App) Logout(ctx context.Context, pc config.Project) (string, error) {
	c, err := a.Connect(pc)
	if err != nil {
		return "", err
	}
	_ = c.Client.Logout(ctx)
	return c.URL, config.DeleteCredentials(a.Home, c.URL)
}
