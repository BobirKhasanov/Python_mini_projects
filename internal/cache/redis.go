package cache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

var (
	redisURL    string
	redisToken  string
	httpClient  *http.Client
	redisOnce   sync.Once
	redisEnabled bool
)

// InitRedis initializes the Upstash Redis REST API client
func InitRedis() error {
	if config.Env.UpstashRedisURL == "" || config.Env.UpstashRedisToken == "" {
		logger.L.Warn("Upstash Redis not configured, using in-memory cache")
		redisEnabled = false
		return nil
	}

	redisOnce.Do(func() {
		redisURL = config.Env.UpstashRedisURL
		redisToken = config.Env.UpstashRedisToken
		httpClient = &http.Client{
			Timeout: 10 * time.Second,
		}
		redisEnabled = true
		logger.L.Info("Upstash Redis REST API client initialized")
	})

	return nil
}

// IsRedisAvailable returns true if Redis is configured and available
func IsRedisAvailable() bool {
	return redisEnabled
}

// redisRequest makes a REST API request to Upstash Redis
func redisRequest(ctx context.Context, command string, args ...interface{}) (interface{}, error) {
	if !IsRedisAvailable() {
		return nil, fmt.Errorf("redis not available")
	}

	// Upstash REST API expects command array directly as request body
	reqBody := append([]interface{}{command}, args...)

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Upstash REST API endpoint format: {base_url}/command
	endpoint := redisURL
	if !strings.HasSuffix(endpoint, "/") {
		endpoint += "/"
	}
	endpoint += "command"

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+redisToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("redis API error: status %d, body: %s", resp.StatusCode, string(body))
	}

	// Upstash REST API returns result directly or wrapped
	var result interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Handle both direct result and wrapped {"result": ...} format
	if resultMap, ok := result.(map[string]interface{}); ok {
		if wrappedResult, exists := resultMap["result"]; exists {
			return wrappedResult, nil
		}
	}

	return result, nil
}

// Set stores a key-value pair in Redis with optional TTL
func Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if !IsRedisAvailable() {
		return fmt.Errorf("redis not available")
	}

	var args []interface{} = []interface{}{key, value}
	if ttl > 0 {
		args = append(args, "EX", int(ttl.Seconds()))
	}

	_, err := redisRequest(ctx, "SET", args...)
	if err != nil {
		return fmt.Errorf("failed to set key: %w", err)
	}

	return nil
}

// Get retrieves a value from Redis by key
func Get(ctx context.Context, key string) (string, error) {
	if !IsRedisAvailable() {
		return "", fmt.Errorf("redis not available")
	}

	result, err := redisRequest(ctx, "GET", key)
	if err != nil {
		return "", fmt.Errorf("failed to get key: %w", err)
	}

	if result == nil {
		return "", fmt.Errorf("key not found")
	}

	// Result can be string, null, or nil
	if result == nil {
		return "", fmt.Errorf("key not found")
	}

	str, ok := result.(string)
	if !ok {
		return "", fmt.Errorf("unexpected result type: %T", result)
	}

	return str, nil
}

// Delete removes a key from Redis
func Delete(ctx context.Context, key string) error {
	if !IsRedisAvailable() {
		return fmt.Errorf("redis not available")
	}

	_, err := redisRequest(ctx, "DEL", key)
	if err != nil {
		return fmt.Errorf("failed to delete key: %w", err)
	}

	return nil
}

// Exists checks if a key exists in Redis
func Exists(ctx context.Context, key string) (bool, error) {
	if !IsRedisAvailable() {
		return false, fmt.Errorf("redis not available")
	}

	result, err := redisRequest(ctx, "EXISTS", key)
	if err != nil {
		return false, fmt.Errorf("failed to check key existence: %w", err)
	}

	// EXISTS returns a number (0 or 1)
	count, ok := result.(float64)
	if !ok {
		// Try int64
		countInt, okInt := result.(int64)
		if !okInt {
			return false, fmt.Errorf("unexpected result type")
		}
		return countInt > 0, nil
	}

	return count > 0, nil
}
