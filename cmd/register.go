package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var registerCmd = &cobra.Command{
	Use:   "register <name>",
	Short: "Register a new user and save the API key on this device",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		name := args[0]

		if viper.ConfigFileUsed() == "" {
			fmt.Fprintln(os.Stderr, "error: no config file found — run 'chatatui init' first")
			os.Exit(1)
		}

		host := viper.GetString("server_addr")
		if host == "" {
			fmt.Fprintln(os.Stderr, "error: 'server_addr' not set in config — run 'chatatui init' first")
			os.Exit(1)
		}

		url := registerURL(host)

		body, _ := json.Marshal(map[string]string{"name": name})
		resp, err := http.Post(url, "application/json", bytes.NewBuffer(body))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: request failed: %v\n", err)
			os.Exit(1)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			var errBody map[string]string
			_ = json.NewDecoder(resp.Body).Decode(&errBody)
			fmt.Fprintf(os.Stderr, "error: server returned %d: %s\n", resp.StatusCode, errBody["error"])
			os.Exit(1)
		}

		var result struct {
			APIKey string `json:"api_key"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to parse response: %v\n", err)
			os.Exit(1)
		}

		path, err := saveAPIKey(host, name, result.APIKey)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to save api_key: %v\n", err)
			fmt.Fprintf(os.Stderr, "your api_key: %s\n", result.APIKey)
			os.Exit(1)
		}

		fmt.Printf("registered as %q — api_key saved to %s\n", name, path)
		if viper.GetString("api_key") != "" {
			fmt.Printf("note: the 'api_key' in %s is still the default — remove it, or start with: chatatui --user %s\n", viper.ConfigFileUsed(), name)
		}
	},
}

func registerURL(host string) string {
	if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "http://" + host
	}
	return host + "/register"
}

func init() {
	rootCmd.AddCommand(registerCmd)
}
