package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a default config file",
	Long:  `Creates a config file with default values if it does not already exist. Uses --config if given, otherwise ~/.chatatui.toml.`,
	Run: func(cmd *cobra.Command, args []string) {
		path := cfgFile
		if path == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: could not determine home directory: %v\n", err)
				os.Exit(1)
			}
			path = filepath.Join(home, ".chatatui.toml")
		}

		if _, err := os.Stat(path); err == nil {
			fmt.Fprintf(os.Stdout, "config file already exists: %s\n", path)
			os.Exit(0)
		}

		if dir := filepath.Dir(path); dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				fmt.Fprintf(os.Stderr, "error: could not create directory: %v\n", err)
				os.Exit(1)
			}
		}

		const defaultConfig = `# chatatui configuration

# Client settings
server_addr = "https://a7d6-81-105-125-87.ngrok-free.app"
api_key     = ""

# Server settings
[server]
addr                  = ":8080"
database_dsn          = "postgres://root:password@localhost:5432/chatatui?sslmode=disable"
redis_url             = "redis://localhost:6379"
message_history_limit = 50
room_list_limit       = 100
rate_limit_requests   = 100
rate_limit_window_secs = 60
message_rate_limit    = 10
message_rate_window_secs = 5
default_channel       = "General"
`

		if err := os.WriteFile(path, []byte(defaultConfig), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "error: could not write config file: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("config file created: %s\n", path)
		fmt.Println("Next steps:")
		fmt.Println("  1. Set server_addr in the config file to point at the server")
		fmt.Println("  2. Register:          chatatui register <name>")
		fmt.Println("  3. Start the client:  chatatui")
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}
