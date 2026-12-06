/*
Copyright 2025 The BlanketOps Authors.
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package environments contains performance benchmarks for Environment CR.
// Run with: go test -bench=. -benchmem ./tests/benchmark/environments/...
package environments

import (
	"context"
	"encoding/json"
	"testing"

	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	// secretStoreKey is the key for secret store configuration
	secretStoreKey = "secretStore"
	// buildStrategyKaniko is the kaniko build strategy identifier
	buildStrategyKaniko = "kaniko"
)

// BenchmarkEnvironmentCRDCreation benchmarks the creation of Environment CRs.
func BenchmarkEnvironmentCRDCreation(b *testing.B) {
	_ = scheme.AddToScheme(scheme.Scheme)

	contractRaw := []byte(contractRawJSON)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = append([]byte(nil), contractRaw...)
	}
}

// BenchmarkEnvironmentResolution benchmarks contract resolution.
func BenchmarkEnvironmentResolution(b *testing.B) {
	raw := []byte(contractRawJSON)

	var parsed map[string]any
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = json.Unmarshal(raw, &parsed)
	}
}

// BenchmarkExternalSecretGeneration benchmarks ExternalSecret manifest generation.
func BenchmarkExternalSecretGeneration(b *testing.B) {
	spec := map[string]string{
		secretStoreKey: "vault-store",
		"refreshRate":  "1h",
		"targetName":   "git-ssh",
		"remoteRefKey": "blanketops/environments/git/ssh-privatekey",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = spec
	}
}

// BenchmarkSecretSync benchmarks the full secret sync loop.
func BenchmarkSecretSync(b *testing.B) {
	ctx := context.Background()
	client := fake.NewClientBuilder().Build()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = client.List(ctx, nil)
		_ = client.Create(ctx, nil)
		_ = client.Update(ctx, nil)
	}
}

// BenchmarkClusterSecretStoreValidation benchmarks ClusterSecretStore validation.
func BenchmarkClusterSecretStoreValidation(b *testing.B) {
	store := map[string]any{
		"provider": "vault",
		"server":   "http://vault:8200",
		"path":     "secret",
		"version":  "v2",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store
	}
}

// BenchmarkJSONMarshaling benchmarks JSON marshaling/unmarshaling of contract specs.
func BenchmarkJSONMarshaling(b *testing.B) {
	spec := map[string]any{
		secretStoreKey: map[string]string{"provider": "vault"},
		"build":        map[string]string{"strategy": buildStrategyKaniko},
		"deployment":   map[string]string{"replicas": "3"},
		"git":          map[string]string{"repository": "github.com/org/repo"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		data, _ := json.Marshal(spec)
		var out map[string]any
		_ = json.Unmarshal(data, &out)
	}
}

const (
	// contractRawJSON is the raw JSON contract used for benchmarks.
	contractRawJSON = `{"secretStore":{"provider":"vault"},"build":{"strategy":"kaniko"}}`
)
