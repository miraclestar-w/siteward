package profile

import (
	"dcim/internal/domain"
	"fmt"
)

func mergeMap(base, overlay domain.JSONMap) domain.JSONMap {
	out := domain.JSONMap{}
	for key, value := range base {
		out[key] = value
	}
	for key, value := range overlay {
		left, right := asMap(out[key]), asMap(value)
		if left != nil && right != nil {
			out[key] = mergeMap(domain.JSONMap(left), domain.JSONMap(right))
		} else {
			out[key] = value
		}
	}
	return out
}

// ResolveCollection preserves model identity and applies declared parent collection fields.
func ResolveCollection(slug string, profiles map[string]domain.DeviceProfile) (domain.DeviceProfile, error) {
	seen := map[string]bool{}
	var resolve func(string) (domain.DeviceProfile, error)
	resolve = func(key string) (domain.DeviceProfile, error) {
		p, ok := profiles[key]
		if !ok {
			return p, fmt.Errorf("missing profile %s", key)
		}
		if seen[key] {
			return p, fmt.Errorf("profile inheritance cycle at %s", key)
		}
		seen[key] = true
		defer delete(seen, key)
		parent, _ := p.CollectTemplate["fallback_profile"].(string)
		if parent != "" {
			base, err := resolve(parent)
			if err != nil {
				return p, err
			}
			p.CollectTemplate = mergeMap(base.CollectTemplate, p.CollectTemplate)
		}
		return p, nil
	}
	return resolve(slug)
}
