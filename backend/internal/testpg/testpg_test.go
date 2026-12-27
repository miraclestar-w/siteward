package testpg

import "testing"

func TestIsolatedDatabaseOnly(test *testing.T) {
	for _, raw := range []string{"", "postgres://localhost/production", "postgres:///dcim_test", "postgres://localhost/dcim_test?dbname=production"} {
		if allowed(raw) {
			test.Fatal("accepted a non-test or ambiguous database")
		}
	}
	if !allowed("postgres://localhost/dcim_test") {
		test.Fatal("isolated test database not recognized")
	}
}
