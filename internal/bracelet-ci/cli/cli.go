package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"bracelet-cicd/internal/bracelet-ci/config"
	"bracelet-cicd/internal/bracelet-ci/server"

	"github.com/spf13/cobra"
)

var EmbeddedCompose []byte

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

var rootCmd = &cobra.Command{
	Use:   "bracelet-ci",
	Short: "braceletCI — self-hosted CI orchestrator",
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Generate secrets and write ~/.bracelet-ci/.env and docker-compose.yml",
	RunE: func(cmd *cobra.Command, args []string) error {
		envPath, _ := config.EnvFilePath()
		composePath, _ := config.ComposeFilePath()
		cfgPath, _ := config.Path()

		if _, err := os.Stat(envPath); err == nil {
			if _, err := os.Stat(composePath); err == nil {
				if _, err := os.Stat(cfgPath); err == nil {
					log.Printf("braceletCI already initialised.")
					log.Printf("  Config:        %s", cfgPath)
					log.Printf("  Env file:      %s", envPath)
					log.Printf("  Compose file:  %s", composePath)
					return nil
				}
			}
		}

		workerToken, err := randomHex(32)
		if err != nil {
			return fmt.Errorf("failed to generate worker token: %w", err)
		}
		redisPassword, err := randomHex(24)
		if err != nil {
			return fmt.Errorf("failed to generate redis password: %w", err)
		}
		postgresPassword, err := randomHex(16)
		if err != nil {
			return fmt.Errorf("failed to generate postgres password: %w", err)
		}

		postgresDSN := fmt.Sprintf("postgres://bracelet:%s@localhost:5432/bracelet?sslmode=disable", postgresPassword)
		redisURL := fmt.Sprintf("redis://:%s@localhost:6379", redisPassword)

		dir, err := config.Dir()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("failed to create config dir: %w", err)
		}

		envContent := fmt.Sprintf(
			"WORKER_TOKEN=%s\nREDIS_PASSWORD=%s\nREDIS_URL=%s\nPOSTGRES_PASSWORD=%s\nDATABASE_URL=%s\nSERVER_HOST=localhost\n",
			workerToken, redisPassword, redisURL, postgresPassword, postgresDSN,
		)
		if err := os.WriteFile(envPath, []byte(envContent), 0600); err != nil {
			return fmt.Errorf("failed to write .env: %w", err)
		}
		if err := os.WriteFile(composePath, EmbeddedCompose, 0644); err != nil {
			return fmt.Errorf("failed to write docker-compose.yml: %w", err)
		}

		cfg := config.Config{
			WorkerToken:      workerToken,
			RedisPassword:    redisPassword,
			RedisURL:         redisURL,
			PostgresPassword: postgresPassword,
			PostgresDSN:      postgresDSN,
		}
		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}

		log.Printf("braceletCI initialised.")
		log.Printf("  Config:        %s", cfgPath)
		log.Printf("  Env file:      %s", envPath)
		log.Printf("  Compose file:  %s", composePath)
		log.Printf("Next: run `bracelet-ci up` to start Redis, Postgres, and the DB service.")
		return nil
	},
}

var upCmd = &cobra.Command{
	Use:   "up",
	Short: "Start Redis, Postgres, and bracelet-db-service, then run the webhook server",
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		envPath, err := config.EnvFilePath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(envPath); os.IsNotExist(err) {
			return fmt.Errorf("no env file found — run `bracelet-ci init` first")
		}
		composePath, err := config.ComposeFilePath()
		if err != nil {
			return err
		}
		if data, err := os.ReadFile(composePath); err == nil && !strings.Contains(string(data), "notify-keyspace-events") {
			log.Printf("[up] warning: %s starts Redis without --notify-keyspace-events, so a job whose worker dies will not be re-queued.", composePath)
			log.Printf("[up] re-run `bracelet-ci init` after removing that file to get the current compose file.")
		}

		log.Printf("Starting Redis and Postgres...")
		if host != "" && host != "localhost" {
			envPath2, _ := config.EnvFilePath()
			existing, _ := os.ReadFile(envPath2)
			updated := strings.ReplaceAll(string(existing), "SERVER_HOST=localhost", "SERVER_HOST="+host)
			os.WriteFile(envPath2, []byte(updated), 0600)
		}
		compose := exec.Command("docker", "compose", "--env-file", envPath, "-f", composePath, "up", "-d")
		compose.Stdout = os.Stdout
		compose.Stderr = os.Stderr
		if err := compose.Run(); err != nil {
			return fmt.Errorf("docker compose up failed: %w", err)
		}

		dir, _ := config.Dir()
		logFile, err := os.OpenFile(filepath.Join(dir, "db-service.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("failed to open db-service log: %w", err)
		}

		dbSvcPath, resolveErr := resolveDBServicePath()
		if resolveErr != nil {
			return resolveErr
		}
		dbSvc := exec.Command(dbSvcPath, "start")
		dbSvc.Env = append(os.Environ(), "GODOTENV_PATH="+envPath)
		dbSvc.Stdout = logFile
		dbSvc.Stderr = logFile
		if err := dbSvc.Start(); err != nil {
			return fmt.Errorf("failed to start bracelet-db-service: %w", err)
		}

		pidPath := filepath.Join(dir, "db-service.pid")
		if err := os.WriteFile(pidPath, []byte(fmt.Sprintf("%d", dbSvc.Process.Pid)), 0644); err != nil {
			return fmt.Errorf("failed to write pid file: %w", err)
		}

		log.Printf("[up] bracelet-db-service started (pid %d) — logs at %s", dbSvc.Process.Pid, filepath.Join(dir, "db-service.log"))
		log.Printf("[up] starting webhook server on :8080...")

		go func() {
			if err := dbSvc.Wait(); err != nil {
				log.Printf("[bracelet-ci] bracelet-db-service exited unexpectedly: %v", err)
				log.Printf("[bracelet-ci] check logs: %s", filepath.Join(dir, "db-service.log"))
				os.Remove(pidPath)
				os.Exit(1)
			}
		}()

		server.Run()
		return nil
	},
}

var downCmd = &cobra.Command{
	Use:   "down",
	Short: "Stop bracelet-db-service and shut down Redis and Postgres",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := config.Dir()
		if err != nil {
			return err
		}
		pidPath := filepath.Join(dir, "db-service.pid")
		pidBytes, err := os.ReadFile(pidPath)
		if err == nil {
			var pid int
			if _, err := fmt.Sscanf(string(pidBytes), "%d", &pid); err == nil {
				if proc, err := os.FindProcess(pid); err == nil {
					proc.Signal(os.Interrupt)
					log.Printf("Stopped bracelet-db-service (pid %d)", pid)
				}
			}
			os.Remove(pidPath)
		}
		envPath, _ := config.EnvFilePath()
		composePath, _ := config.ComposeFilePath()
		compose := exec.Command("docker", "compose", "--env-file", envPath, "-f", composePath, "down")
		compose.Stdout = os.Stdout
		compose.Stderr = os.Stderr
		if err := compose.Run(); err != nil {
			return fmt.Errorf("docker compose down failed: %w", err)
		}
		log.Printf("[down] done.")
		return nil
	},
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Run only the webhook and dashboard server",
	Long: "Run the webhook and dashboard server on :8080 and nothing else.\n\n" +
		"Unlike `up`, this does not start Redis, Postgres or the DB service: it expects\n" +
		"them to already be running, which is how the container image is used.",
	RunE: func(cmd *cobra.Command, args []string) error {
		server.Run()
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show status of braceletCI services",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, _ := config.Dir()
		pidPath := filepath.Join(dir, "db-service.pid")
		pidBytes, err := os.ReadFile(pidPath)
		if err == nil {
			log.Printf("bracelet-db-service pid: %s", strings.TrimSpace(string(pidBytes)))
		} else {
			log.Printf("bracelet-db-service: not running")
		}
		envPath, _ := config.EnvFilePath()
		composePath, _ := config.ComposeFilePath()
		compose := exec.Command("docker", "compose", "--env-file", envPath, "-f", composePath, "ps")
		compose.Stdout = os.Stdout
		compose.Stderr = os.Stderr
		return compose.Run()
	},
}

func Execute() {
	upCmd.Flags().String("host", "localhost", "Public IP or hostname of this server (used by remote workers)")
	rootCmd.AddCommand(initCmd, upCmd, downCmd, statusCmd, serveCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
