package profile

import (
	"dcim/internal/domain"
	"testing"
)

func TestResolveCollectionPreservesModelAndInheritsMetrics(t *testing.T) {
	profiles := map[string]domain.DeviceProfile{
		"base":  {Slug: "base", CollectTemplate: domain.JSONMap{"snmp": domain.JSONMap{"device_metrics": domain.JSONMap{"battery": "standard", "load": "standard"}}}},
		"model": {Slug: "model", CollectTemplate: domain.JSONMap{"fallback_profile": "base", "snmp": domain.JSONMap{"device_metrics": domain.JSONMap{"load": "model"}}}},
	}
	got, err := ResolveCollection("model", profiles)
	if err != nil {
		t.Fatal(err)
	}
	metrics := asMap(asMap(got.CollectTemplate["snmp"])["device_metrics"])
	if got.Slug != "model" || metrics["battery"] != "standard" || metrics["load"] != "model" {
		t.Fatal("model inheritance lost identity or metrics")
	}
	profiles["base"] = domain.DeviceProfile{Slug: "base", CollectTemplate: domain.JSONMap{"fallback_profile": "model"}}
	if _, err := ResolveCollection("model", profiles); err == nil {
		t.Fatal("cycle was accepted")
	}
}
