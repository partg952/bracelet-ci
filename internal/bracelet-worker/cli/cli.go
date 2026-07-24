package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	workerconfig "bracelet-cicd/internal/bracelet-worker/config"
	"bracelet-cicd/internal/bracelet-worker/runner"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "bracelet-worker",
	Short: "braceletCI worker — polls Redis and runs CI jobs",
}

var initCmd = &cobra.Command{
	Use:   "init <api_url> <token>",
	Short: "Register with bracelet-ci and save Redis URL to config",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		apiURL := strings.TrimRight(args[0], "/")
		token := args[1]

		payload, _ := json.Marshal(map[string]string{"token": token})
		resp, err := http.Post(
			apiURL+"/worker/register",
			"application/json",
			bytes.NewReader(payload),
		)
		if err != nil {
			return fmt.Errorf("failed to reach bracelet-ci at %s: %w", apiURL, err)
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("registration failed (%s): %s", resp.Status, strings.TrimSpace(string(body)))
		}

		var result struct {
			RedisURL     string `json:"redis_url"`
			DBServiceURL string `json:"db_service_url"`
		}
		if err := json.Unmarshal(body, &result); err != nil || result.RedisURL == "" {
			return fmt.Errorf("unexpected response from bracelet-ci: %s", string(body))
		}

		cfg := workerconfig.Config{
			APIURL:       apiURL,
			RedisURL:     result.RedisURL,
			DBServiceURL: result.DBServiceURL,
		}
		if err := workerconfig.Save(cfg); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}

		log.Printf("Worker registered.")
		log.Printf("  API URL:        %s", apiURL)
		log.Printf("  Redis URL:      %s", result.RedisURL)
		log.Printf("  DB Service URL: %s", result.DBServiceURL)
		log.Printf("Run `bracelet-worker start` to begin polling for jobs.")
		return nil
	},
}

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start polling Redis for jobs",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runner.Run()
	},
}

func Execute() {
	rootCmd.AddCommand(initCmd, startCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
