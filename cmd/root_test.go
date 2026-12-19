package cmd

import (
	"os"
	"path/filepath"
	"testing"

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
	t.Cleanup(func() { cfgFile = "" })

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
		{name: "missing api_key", config: "server_addr = \"localhost:8080\"\n", wantErr: "run 'chatatui register <name>'"},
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
