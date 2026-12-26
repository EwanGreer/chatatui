package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Without the scheme, because http and https lead to the same server, and without ":", because Windows does not allow it.
var serverDirName = strings.NewReplacer("https://", "", "http://", "", "/", "_", ":", "_")

// Not in the config file, so that people can share one config between devices and users.
// One directory per server, because the same name on two servers is two users with different keys.
func keyDir(server string) (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".chatatui-keys", serverDirName.Replace(server)), err
}

func saveAPIKey(server, user, apiKey string) (string, error) {
	dir, err := keyDir(server)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, user)
	return path, os.WriteFile(path, []byte(apiKey+"\n"), 0o600)
}

func loadAPIKey(server, user string) (string, error) {
	dir, err := keyDir(server)
	if err != nil {
		return "", err
	}

	if user == "" {
		// The pattern skips files such as .DS_Store.
		names, _ := fs.Glob(os.DirFS(dir), "[^.]*")
		switch len(names) {
		case 0:
			return "", fmt.Errorf("no API key for %s — run 'chatatui register <name>' to register", server)
		case 1:
			user = names[0]
		default:
			return "", fmt.Errorf("more than one user for %s — add --user with one of: %s", server, strings.Join(names, ", "))
		}
	}

	key, err := os.ReadFile(filepath.Join(dir, user))
	if err != nil {
		return "", fmt.Errorf("no API key for user %q (%w) — run 'chatatui register %s' to register", user, err, user)
	}
	return strings.TrimSpace(string(key)), nil
}
