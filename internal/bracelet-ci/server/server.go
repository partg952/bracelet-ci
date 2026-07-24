package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"bracelet-cicd/internal/bracelet-ci/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

var EmbeddedFrontend fs.FS

const heartbeatPrefix = "heartbeat:"

type RepoInfo struct {
	CloneUrl string `json:"clone_url"`
}

type PushEvent struct {
	Repository RepoInfo `json:"repository"`
	After      string   `json:"after"`
}

type Job struct {
	JobId     string    `json:"job_id"`
	ProjectId string    `json:"project_id,omitempty"`
	RepoUrl   string    `json:"repo_url"`
	CommitSha string    `json:"commit_sha"`
	CreatedAt time.Time `json:"created_at"`
}

type DBEvent struct {
	Method     string `json:"method"`
	EntityName string `json:"entity_name"`
	Operation  string `json:"operation,omitempty"`
	EntityData any    `json:"entity_data"`
}

func watchExpiredHeartbeats(ctx context.Context, client *redis.Client, queue string) {
	pubsub := client.PSubscribe(ctx, "__keyevent@*__:expired")
	defer pubsub.Close()
	log.Printf("[heartbeat] watching for expired job heartbeats")
	for msg := range pubsub.Channel() {
		key := msg.Payload
		if !strings.HasPrefix(key, heartbeatPrefix) {
			continue
		}
		jobId := strings.TrimPrefix(key, heartbeatPrefix)
		log.Printf("[heartbeat] job %s expired — re-queuing", jobId)
		if err := client.LPush(ctx, queue, jobId).Err(); err != nil {
			log.Printf("[heartbeat] failed to re-queue %s: %v", jobId, err)
		}
	}
}

func parsePushEvent(body []byte, contentType string) (PushEvent, error) {
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return PushEvent{}, err
		}
		payload := values.Get("payload")
		if payload == "" {
			return PushEvent{}, err
		}
		body = []byte(payload)
	}
	var event PushEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return PushEvent{}, err
	}
	return event, nil
}

func queryProjectIdByRepoUrl(ctx *gin.Context, dbServiceURL string, repoUrl string) (string, error) {
	event := DBEvent{
		Method:     "query",
		EntityName: "project",
		Operation:  "get_by_repo_url",
		EntityData: map[string]string{"repo_url": repoUrl},
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx.Request.Context(), http.MethodPost,
		strings.TrimRight(dbServiceURL, "/")+"/event", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", nil
	}
	var project struct {
		ProjectId string `json:"project_id"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		return "", err
	}
	return project.ProjectId, nil
}

func sendDBEvent(ctx *gin.Context, dbServiceURL string, event DBEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx.Request.Context(), http.MethodPost,
		strings.TrimRight(dbServiceURL, "/")+"/event", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("[db] event failed: %s", strings.TrimSpace(string(body)))
	}
	return nil
}

func webhookHandler(dbServiceURL string, client *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		if githubEvent := c.GetHeader("X-GitHub-Event"); githubEvent != "" && githubEvent != "push" {
			c.JSON(http.StatusOK, gin.H{"status": "ignored", "event": githubEvent})
			return
		}
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
			return
		}
		event, err := parsePushEvent(body, c.GetHeader("Content-Type"))
		if err != nil {
			log.Printf("[webhook] parse error: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if event.Repository.CloneUrl == "" || event.After == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "push event is missing repository.clone_url or after"})
			return
		}
		jobInstance := Job{
			JobId:     uuid.New().String(),
			RepoUrl:   event.Repository.CloneUrl,
			CommitSha: event.After,
			CreatedAt: time.Now(),
		}
		projectId, err := queryProjectIdByRepoUrl(c, dbServiceURL, event.Repository.CloneUrl)
		if err != nil {
			log.Printf("[webhook] could not resolve project for repo %s: %v", event.Repository.CloneUrl, err)
		} else {
			jobInstance.ProjectId = projectId
		}
		if err := sendDBEvent(c, dbServiceURL, DBEvent{
			Method:     "create",
			EntityName: "job",
			EntityData: jobInstance,
		}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if err := client.LPush(c.Request.Context(), "job_queue", jobInstance.JobId).Err(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusOK)
	}
}

func workerRegisterHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Token string `json:"token"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || body.Token == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
			return
		}
		expectedToken := os.Getenv("WORKER_TOKEN")
		if expectedToken == "" || body.Token != expectedToken {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		host := c.Request.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}

		redisPassword := os.Getenv("REDIS_PASSWORD")
		c.JSON(http.StatusOK, gin.H{
			"redis_url":      fmt.Sprintf("redis://:%s@%s:6379", redisPassword, host),
			"db_service_url": fmt.Sprintf("http://%s:8081", host),
		})
	}
}

func Run() {
	envPath, _ := config.EnvFilePath()
	godotenv.Load(envPath)

	dbServiceURL := os.Getenv("DB_SERVICE_URL")
	if dbServiceURL == "" {
		dbServiceURL = "http://localhost:8081"
	}

	opts, err := redis.ParseURL(os.Getenv("REDIS_URL"))
	if err != nil {
		log.Fatalf("[server] Redis URL parse failed: %v", err)
	}
	client := redis.NewClient(opts)
	defer client.Close()

	go watchExpiredHeartbeats(context.Background(), client, "job_queue")

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Type"},
		AllowCredentials: false,
	}))

	staticServer := http.FileServer(http.FS(EmbeddedFrontend))
	r.POST("/worker/register", workerRegisterHandler())
	r.POST("/webhook", webhookHandler(dbServiceURL, client))

	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/assets/") {
			staticServer.ServeHTTP(c.Writer, c.Request)
			return
		}
		indexFile, err := EmbeddedFrontend.Open("index.html")
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		defer indexFile.Close()
		content, _ := io.ReadAll(indexFile)
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	})

	log.Printf("[server] listening on :8080")
	r.Run(":8080")
}
