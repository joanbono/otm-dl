package main

import (
	"github.com/joanbono/otm-dl/internal"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func main() {
	// Setup logrus with colors
	logrus.SetFormatter(&logrus.TextFormatter{
		ForceColors:     true,
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
	})

	rootCmd := &cobra.Command{
		Use:     "otm-dl",
		Short:   "Download Garmin OpenTopoMap files by config 🗺️",
		Version: "1.0.0",
	}

	// Global debug flag
	rootCmd.PersistentFlags().BoolVarP(&internal.Debug, "debug", "d", false, "Enable debug logging 🔍")

	// Add subcommands
	rootCmd.AddCommand(internal.NewDownloadCmd())
	rootCmd.AddCommand(internal.NewUpdateCmd())

	if err := rootCmd.Execute(); err != nil {
		logrus.WithError(err).Fatal("Command failed 💥")
	}
}
