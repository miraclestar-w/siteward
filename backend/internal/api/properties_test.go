package api

import (
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
)

// Property 8: Attachment magic-byte MIME sniffer blocks arbitrary disguised HTML/SVG/JS scripts & mismatched extensions
func TestPropAttachmentSnifferBlocksSpoofedPayloads(t *testing.T) {
	cfg := &quick.Config{MaxCount: 300}
	exts := []string{".jpg", ".jpeg", ".png", ".webp", ".pdf", ".html", ".svg", ".js", ".exe"}
	evilPrefixes := []string{"<script>", "<html>", "<svg onload=", "<?php", "#!/bin/sh", "MZ\x90\x00"}

	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		ext := exts[rng.Intn(len(exts))]
		prefix := evilPrefixes[rng.Intn(len(evilPrefixes))]
		payload := []byte(prefix + strings.Repeat("x", rng.Intn(64)))
		_, _, ok := sniffSafeAttachmentType(payload, ext)
		if ok {
			return false
		}
		// Valid PNG bytes paired with mismatched .pdf extension MUST ALSO fail
		pngHead := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
		if _, _, badMatch := sniffSafeAttachmentType(pngHead, ".pdf"); badMatch {
			return false
		}
		return true
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("Attachment sniffer security property violated: %v", err)
	}
}

// Property 9: Rate window mapping never falls outside supported PromQL intervals
func TestPropRateWindowForStepValid(t *testing.T) {
	for step := -10; step <= 600; step++ {
		w := rateWindowForStep(step)
		switch w {
		case "30s", "1m", "2m", "5m":
		default:
			t.Fatalf("invalid rate window %q for step=%d", w, step)
		}
	}
}
