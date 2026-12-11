// Package provider defines the MediaProvider interface and implementations
// for different storage backends (local filesystem, S3-compatible, remote fyom).
//
// Config types and parsers are exported for use by the S3 importer,
// which needs to create its own S3 client from the same config format.
package provider

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// S3Config holds the configuration for an S3-compatible storage provider.
// It is deserialized from the raw JSON stored in the providers table.
type S3Config struct {
	Bucket          string `json:"bucket"`
	Region          string `json:"region"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	// SessionToken is optional; set for temporary (STS) credentials.
	SessionToken string `json:"session_token,omitempty"`
	// SignURLExpire is the presigned stream URL lifetime in hours.
	// Zero uses the default (1h). Maximum 168 (SigV4 presign limit).
	// Poster/backdrop/logo URLs keep their fixed 24h lifetime.
	SignURLExpire int `json:"sign_url_expire,omitempty"`
	// Endpoint is optional. Empty means AWS S3.
	// Set for compatible services:
	//   Wasabi:  https://s3.wasabisys.com
	//   B2:      https://s3.us-west-000.backblazeb2.com
	//   MinIO:   http://minio:9000
	Endpoint string `json:"endpoint"`
	// PathPrefix is the optional S3 key prefix used by the importer to scope
	// which objects belong to this provider. It is NOT prepended by the
	// provider at URL-generation time — file_path already contains the full key.
	PathPrefix string `json:"path_prefix"`
	// ForcePathStyle optionally forces path-style addressing
	// (https://endpoint/bucket/key instead of https://bucket.endpoint/key).
	// Nil means automatic: path-style when a custom Endpoint is set,
	// virtual-host style for AWS S3. Point it at false to use
	// virtual-host style even with a custom endpoint, or true to force
	// path-style (e.g. MinIO with a bucket name that is not a valid DNS
	// label, or endpoints with self-signed certificates).
	ForcePathStyle *bool `json:"force_path_style,omitempty"`
	// CDNBaseURL is optional. When non-empty, the scheme+host of generated
	// presigned URLs is replaced with this value.
	// Example: "https://cdn.example.com"
	// The query string (signature params) is preserved unchanged.
	CDNBaseURL string `json:"cdn_base_url"`
}

// UsePathStyle resolves the effective addressing style: an explicit
// ForcePathStyle setting wins; otherwise path-style is used whenever a
// custom Endpoint is configured (historical default).
func (c S3Config) UsePathStyle() bool {
	if c.ForcePathStyle != nil {
		return *c.ForcePathStyle
	}
	return c.Endpoint != ""
}

// ParseS3Config deserializes and validates an S3Config from raw JSON.
// Returns an error if required fields are missing or the JSON is invalid.
func ParseS3Config(raw string) (S3Config, error) {
	var cfg S3Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, fmt.Errorf("invalid S3 config JSON: %w", err)
	}
	if cfg.Bucket == "" {
		return cfg, fmt.Errorf("S3 config: bucket is required")
	}
	if cfg.Region == "" {
		return cfg, fmt.Errorf("S3 config: region is required")
	}
	if cfg.AccessKeyID == "" {
		return cfg, fmt.Errorf("S3 config: access_key_id is required")
	}
	if cfg.SecretAccessKey == "" {
		return cfg, fmt.Errorf("S3 config: secret_access_key is required")
	}
	if strings.ContainsAny(cfg.Bucket, " \t/") {
		return cfg, fmt.Errorf("S3 config: bucket is invalid")
	}
	if cfg.Endpoint != "" && !isHTTPURL(cfg.Endpoint) {
		return cfg, fmt.Errorf("S3 config: endpoint must be an http(s) URL")
	}
	if cfg.CDNBaseURL != "" && !isHTTPURL(cfg.CDNBaseURL) {
		return cfg, fmt.Errorf("S3 config: cdn_base_url must be an http(s) URL")
	}
	if cfg.SignURLExpire < 0 || cfg.SignURLExpire > 168 {
		return cfg, fmt.Errorf("S3 config: sign_url_expire must be 0-168 hours")
	}
	return cfg, nil
}

func isHTTPURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}
