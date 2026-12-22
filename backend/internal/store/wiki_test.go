package store

import (
	"archive/zip"
	"bytes"
	"testing"

	"dcim/internal/domain"
)

func TestBuildWikiZIPBytesAndMaskConfig(t *testing.T) {
	cfg := &domain.WikiSyncConfig{
		Provider: "feishu_wiki",
		BaseURL:  "https://open.feishu.cn/wiki/push",
		SpaceKey: "siteward-ops",
		APIToken: "secret-wiki-token-1234",
		Enabled:  true,
	}
	masked := MaskWikiConfig(cfg)
	if masked.APIToken != "******" {
		t.Fatalf("expected masked token ******, got %q", masked.APIToken)
	}
	if cfg.APIToken != "secret-wiki-token-1234" {
		t.Fatalf("expected original config unchanged")
	}

	docs := []domain.WikiSyncPage{
		{DocKey: "01-ledger/workplaces-overview", Section: "01-活台账", Title: "职场总册", Markdown: "# 职场总册\n"},
		{DocKey: "04-qa/qa-handbook", Section: "04-故障与QA", Title: "QA 手册", Markdown: "# QA\n"},
	}
	raw, err := BuildWikiZIPBytes(docs)
	if err != nil {
		t.Fatalf("BuildWikiZIPBytes error: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open generated zip: %v", err)
	}
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"README.md", "01-ledger/workplaces-overview.md", "04-qa/qa-handbook.md"} {
		if !names[want] {
			t.Fatalf("missing zip entry %q (got %v)", want, names)
		}
	}
}
