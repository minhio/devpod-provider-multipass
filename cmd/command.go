package cmd

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/minhio/devpod-provider-multipass/pkg/devpod"
	"github.com/spf13/cobra"
)

// commandCmd represents the command command
var commandCmd = &cobra.Command{
	Use:   "command",
	Short: "Command an instance",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return devpod.Command(ctx)
	},
}

func init() {
	rootCmd.AddCommand(commandCmd)
}
