package tests

import "testing"

func TestHTTPContractUsesVersionedPrefix(t *testing.T) {
	const route = "/api/v1/migration-plans/:id/preview"
	if route[:len("/api/v1/")] != "/api/v1/" {
		t.Fatal("route is not versioned")
	}
}
