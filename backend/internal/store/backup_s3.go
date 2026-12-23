package store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

// BackupS3Config configures zero-dependency S3/MinIO/OSS-compatible off-site backup upload.
type BackupS3Config struct {
	Endpoint  string
	Bucket    string
	Prefix    string
	Region    string
	AccessKey string
	SecretKey string
}

// LoadBackupS3ConfigFromEnv reads optional off-site S3 archival settings from environment variables.
func LoadBackupS3ConfigFromEnv() BackupS3Config {
	region := strings.TrimSpace(os.Getenv("BACKUP_S3_REGION"))
	if region == "" {
		region = "us-east-1"
	}
	return BackupS3Config{
		Endpoint:  strings.TrimRight(strings.TrimSpace(os.Getenv("BACKUP_S3_ENDPOINT")), "/"),
		Bucket:    strings.Trim(strings.TrimSpace(os.Getenv("BACKUP_S3_BUCKET")), "/"),
		Prefix:    strings.Trim(strings.TrimSpace(os.Getenv("BACKUP_S3_PREFIX")), "/"),
		Region:    region,
		AccessKey: strings.TrimSpace(os.Getenv("BACKUP_S3_ACCESS_KEY")),
		SecretKey: strings.TrimSpace(os.Getenv("BACKUP_S3_SECRET_KEY")),
	}
}

// Enabled reports whether all required S3 off-site parameters are configured.
func (c BackupS3Config) Enabled() bool {
	return c.Endpoint != "" && c.Bucket != "" && c.AccessKey != "" && c.SecretKey != ""
}

// BuildS3PutRequest constructs an AWS Signature Version 4 signed HTTP PUT request (path-style for S3/MinIO compatibility).
func BuildS3PutRequest(ctx context.Context, cfg BackupS3Config, objectName string, payload []byte, now time.Time) (*http.Request, string, error) {
	if !cfg.Enabled() {
		return nil, "", errors.New("s3 off-site backup is not configured")
	}
	if err := ValidateOutboundURL(cfg.Endpoint); err != nil {
		return nil, "", fmt.Errorf("invalid BACKUP_S3_ENDPOINT: %w", err)
	}
	base, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, "", err
	}
	keyParts := []string{cfg.Bucket}
	if cfg.Prefix != "" {
		keyParts = append(keyParts, cfg.Prefix)
	}
	keyParts = append(keyParts, strings.TrimLeft(objectName, "/"))
	canonicalURI := "/" + path.Clean(strings.Join(keyParts, "/"))

	targetURL := *base
	targetURL.Path = canonicalURI
	targetURL.RawQuery = ""

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, "", err
	}

	utc := now.UTC()
	amzDate := utc.Format("20060102T150405Z")
	dateStamp := utc.Format("20060102")
	payloadHash := s3SHA256Hex(payload)

	req.Header.Set("Host", targetURL.Host)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)
	req.ContentLength = int64(len(payload))

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", targetURL.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		s3SHA256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveAWS4Key(cfg.SecretKey, dateStamp, cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))
	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		cfg.AccessKey, credentialScope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)

	objectURI := fmt.Sprintf("s3://%s/%s", cfg.Bucket, strings.TrimPrefix(canonicalURI, "/"+cfg.Bucket+"/"))
	return req, objectURI, nil
}

// UploadBackupToS3 uploads a backup archive to an S3-compatible endpoint using AWS SigV4.
func UploadBackupToS3(ctx context.Context, cfg BackupS3Config, objectName string, payload []byte) (string, error) {
	req, objectURI, err := BuildS3PutRequest(ctx, cfg, objectName, payload, time.Now())
	if err != nil {
		return "", err
	}
	client := OutboundHTTPClient()
	client.Timeout = 45 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("s3 upload failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("s3 upload returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return objectURI, nil
}

func s3SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func deriveAWS4Key(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte("aws4_request"))
}
