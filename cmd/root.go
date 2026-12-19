/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/EwanGreer/chatatui/internal/client/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "chatatui",
	Short: "A TUI based real time chat app",
	Long:  ``,
	Run: func(cmd *cobra.Command, args []string) {
		if len(os.Getenv("DEBUG")) > 0 {
			f, err := tea.LogToFile("debug.log", "debug")
			if err != nil {
				fmt.Println("fatal:", err)
				os.Exit(1)
			}
			defer func() { _ = f.Close() }()
		}

		cfg, err := loadConfig()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}

		if _, err := tea.NewProgram(ui.NewModel(cfg), tea.WithAltScreen()).Run(); err != nil {
			panic(err)
		}
	},
}

// loadConfig returns the client settings from the config file that initConfig read.
func loadConfig() (ui.Config, error) {
	path := viper.ConfigFileUsed()
	if path == "" {
		return ui.Config{}, errors.New("no config file found — run 'chatatui init' first")
	}

	cfg := ui.Config{
		ServerAddr: viper.GetString("server_addr"),
		APIKey:     viper.GetString("api_key"),
	}
	if cfg.ServerAddr == "" {
		return ui.Config{}, fmt.Errorf("'server_addr' not set in %s (renamed from 'host') — set it to the server address", path)
	}
	// init cannot add a key to a config that exists, so register is the fix until #16 lands.
	if cfg.APIKey == "" {
		return ui.Config{}, fmt.Errorf("'api_key' not set in %s — run 'chatatui register <name>' to register", path)
	}
	return cfg, nil
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.chatatui.toml)")
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		viper.AddConfigPath(home)
		viper.SetConfigType("toml")
		viper.SetConfigName(".chatatui")
	}

	// Without a prefix, unrelated variables such as API_KEY or HOST override the config file.
	viper.SetEnvPrefix("CHATATUI")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		// Commands that need a config report a friendlier message; only fail
		// hard for a malformed file or a missing --config path. The init
		// command creates the file, so a missing path is expected there.
		if isMissingConfigErr(err) && (cfgFile == "" || isInitCommand()) {
			return
		}
		log.Fatal("could not load config", "error", err)
	}
}

// isMissingConfigErr reports whether err means the config file does not exist.
// With an explicit --config path viper returns a raw *fs.PathError, while the
// search-based default returns viper.ConfigFileNotFoundError.
func isMissingConfigErr(err error) bool {
	if _, ok := err.(viper.ConfigFileNotFoundError); ok {
		return true
	}
	return os.IsNotExist(err)
}

func isInitCommand() bool {
	cmd, _, err := rootCmd.Find(os.Args[1:])
	return err == nil && cmd.Name() == "init"
}
