
package qdrant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	client, err := NewClient(Config{
		URL:        "http://127.0.0.1:6333",
		Collection: "agent365_chunks",
		VectorSize: 1024,
		Distance:   "Cosine",
		Timeout:    5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	if client.Collection() != "agent365_chunks" {
		t.Fatalf("unexpected collection: %s", client.Collection())
	}
	if client.VectorSize() != 1024 {
		t.Fatalf("unexpected vector size: %d", client.VectorSize())
	}
}

func TestNewClientInvalidConfig(t *testing.T) {
	_, err := NewClient(Config{
		Collection: "agent365_chunks",
	})
	if err == nil {
		t.Fatal("expected error for empty URL")
	}
}

func TestEnsureCollectionExisting(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Fatalf("unexpected method: %s", r.Method)
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{
					"status":                 "green",
					"indexed_vectors_count":  0,
					"points_count":           0,
					"config": map[string]any{
						"params": map[string]any{
							"vectors": map[string]any{
								"size":     1024,
								"distance": "Cosine",
							},
						},
					},
				},
				"status": "ok",
			})
		},
	))
	defer server.Close()

	client, err := NewClient(Config{
		URL:        server.URL,
		Collection: "agent365_chunks",
		VectorSize: 1024,
		Distance:   "Cosine",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := client.EnsureCollection(context.Background()); err != nil {
		t.Fatalf("EnsureCollection failed: %v", err)
	}
}

func TestEnsureCollectionMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{
					"config": map[string]any{
						"params": map[string]any{
							"vectors": map[string]any{
								"size":     768,
								"distance": "Cosine",
							},
						},
					},
				},
			})
		},
	))
	defer server.Close()

	client, err := NewClient(Config{
		URL:        server.URL,
		Collection: "agent365_chunks",
		VectorSize: 1024,
		Distance:   "Cosine",
	})
	if err != nil {
		t.Fatal(err)
	}

	err = client.EnsureCollection(context.Background())
	if err == nil {
		t.Fatal("expected vector size mismatch error")
	}
}
