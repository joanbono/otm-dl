package internal

import (
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func NewUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Check for new map version 🔄",
		RunE: func(cmd *cobra.Command, args []string) error {
			if Debug {
				logrus.SetLevel(logrus.DebugLevel)
			}

			last, err := readLastDownloadDate()
			if err != nil {
				return fmt.Errorf("cannot read last-download file: %w", err)
			}

			current, err := fetchLastUpdateDate()
			if err != nil {
				return fmt.Errorf("failed to fetch current update date: %w", err)
			}

			fmt.Printf("🗓️  Last downloaded: %s\n", last)
			fmt.Printf("🗓️  Server latest:   %s\n", current)

			if current > last {
				fmt.Println("🚀 There is a new version available!")
			} else {
				fmt.Println("😌 No new version available.")
			}
			return nil
		},
	}
	return cmd
}
