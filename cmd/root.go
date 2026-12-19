/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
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

		cfg := ui.Config{
			ServerAddr: viper.GetString("host"),
			APIKey:     viper.GetString("api_key"),
		}

		if viper.ConfigFileUsed() == "" {
			fmt.Fprintln(os.Stderr, "error: no config file found — run 'chatatui init' first")
			os.Exit(1)
		}

		if cfg.ServerAddr == "" {
			fmt.Fprintln(os.Stderr, "error: 'host' not set — edit your config file to point at the server")
			os.Exit(1)
		}

		if cfg.APIKey == "" {
			fmt.Fprintln(os.Stderr, "error: 'api_key' not set — run 'chatatui register <name>' to register")
			os.Exit(1)
		}

		if _, err := tea.NewProgram(ui.NewModel(cfg), tea.WithAltScreen()).Run(); err != nil {
			panic(err)
		}
	},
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
