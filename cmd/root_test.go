package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/EwanGreer/chatatui/internal/client/keys"
	"github.com/EwanGreer/chatatui/internal/client/ui"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useConfig makes initConfig read a config file that holds content, or find
// no config file when content is empty.
func useConfig(t *testing.T, content string) {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Cleanup(func() { cfgFile, userName = "", "" })

	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgFile = ""
	if content != "" {
		cfgFile = filepath.Join(home, "config.toml")
		require.NoError(t, os.WriteFile(cfgFile, []byte(content), 0o600))
	}
	initConfig()
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		want    ui.Config
		wantErr string
	}{
		{
			name:   "valid",
			config: "server_addr = \"localhost:8080\"\napi_key = \"key\"\n",
			want:   ui.Config{ServerAddr: "localhost:8080", APIKey: "key"},
		},
		{name: "no config file", wantErr: "run 'chatatui init'"},
		{name: "missing server_addr", config: "api_key = \"key\"\n", wantErr: "'server_addr' not set"},
		{name: "old host key", config: "host = \"localhost:8080\"\napi_key = \"key\"\n", wantErr: "renamed from 'host'"},
		{name: "no API key", config: "server_addr = \"localhost:8080\"\n", wantErr: "run 'chatatui register <name>'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useConfig(t, tt.config)

			got, err := loadConfig()

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadConfig_EnvOverridesNeedPrefix(t *testing.T) {
	useConfig(t, "server_addr = \"localhost:8080\"\napi_key = \"file-key\"\n")
	t.Setenv("SERVER_ADDR", "elsewhere:1")
	t.Setenv("API_KEY", "another-tools-secret")
	t.Setenv("CHATATUI_API_KEY", "env-key")

	got, err := loadConfig()

	require.NoError(t, err)
	assert.Equal(t, ui.Config{ServerAddr: "localhost:8080", APIKey: "env-key"}, got)
}

func TestLoadConfig_SelectsUser(t *testing.T) {
	const server = "https://chat.example.com"
	tests := []struct {
		name       string
		registered []string
		user       string
		apiKey     string
		want       string
		wantErr    string
	}{
		{name: "the only user", registered: []string{"alice"}, want: "alice-key"},
		{name: "more than one user", registered: []string{"alice", "bob"}, wantErr: "--user with one of: alice, bob"},
		{name: "user not registered", registered: []string{"alice"}, user: "carol", wantErr: "run 'chatatui register carol'"},
		{name: "api_key before the only user", registered: []string{"alice"}, apiKey: "config-key", want: "config-key"},
		{name: "--user before api_key", registered: []string{"alice"}, user: "alice", apiKey: "config-key", want: "alice-key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useConfig(t, fmt.Sprintf("server_addr = %q\napi_key = %q\n", server, tt.apiKey))
			userName = tt.user
			_, err := keys.Save("localhost:8080", "dave", "key-for-another-server")
			require.NoError(t, err)
			for _, name := range tt.registered {
				_, err := keys.Save(server, name, name+"-key")
				require.NoError(t, err)
			}

			got, err := loadConfig()

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.APIKey)
		})
	}
}

func TestRegister_UsersShareOneConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = fmt.Fprintf(w, `{"api_key":"%s-key"}`, body.Name)
	}))
	t.Cleanup(srv.Close)
	useConfig(t, fmt.Sprintf("server_addr = %q\n", srv.URL))

	names := []string{"alice", "bob"}
	for _, name := range names {
		registerCmd.Run(registerCmd, []string{name})
	}

	for _, name := range names {
		userName = name
		got, err := loadConfig()
		require.NoError(t, err)
		assert.Equal(t, name+"-key", got.APIKey)
	}
}
