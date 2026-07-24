package cli

import (
	"os"

	"bracelet-cicd/internal/bracelet-DB-service/server"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "bracelet-db-service",
	Short: "braceletCI database event and SSE service",
}

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the bracelet-db-service HTTP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		port, _ := cmd.Flags().GetString("port")
		server.Run(port)
		return nil
	},
}

func Execute() {
	startCmd.Flags().String("port", "8081", "Port to listen on")
	rootCmd.AddCommand(startCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
