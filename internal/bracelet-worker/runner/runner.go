package runner

import (
	"context"
	"log"

	workerconfig "bracelet-cicd/internal/bracelet-worker/config"
	"bracelet-cicd/internal/bracelet-worker/worker"

	"github.com/redis/go-redis/v9"
)

func Run() error {
	cfg, err := workerconfig.Load()
	if err != nil {
		return err
	}

	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}

	client := redis.NewClient(opts)
	log.Printf("[worker] connected to Redis, polling job_queue...")

	w := worker.New(client, cfg.DBServiceURL, "job_queue", 0)
	w.Start(context.Background())
	return nil
}
