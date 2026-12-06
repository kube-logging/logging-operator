// Copyright © 2026 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package controllers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	loggingv1beta1 "github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

// recordingClient records what the reconciler sends to the API server. The fake
// client does not model server-side apply field ownership, so the regression test
// asserts the request shape instead: a finalizer change must be a merge patch that
// contains nothing but metadata.finalizers.
type recordingClient struct {
	client.Client
	requests []recordedRequest
}

type recordedRequest struct {
	operation string
	patchType types.PatchType
	body      []byte
}

func (c *recordingClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	body, err := patch.Data(obj)
	if err != nil {
		return err
	}
	c.requests = append(c.requests, recordedRequest{operation: "patch", patchType: patch.Type(), body: body})
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func (c *recordingClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	c.requests = append(c.requests, recordedRequest{operation: "update"})
	return c.Client.Update(ctx, obj, opts...)
}

func TestConfigFinalizerPatchesOnlyFinalizers(t *testing.T) {
	tests := []struct {
		name      string
		finalizer string
		reconcile func(*LoggingReconciler, context.Context, *loggingv1beta1.Logging, bool) (bool, error)
	}{
		{
			name:      "fluentdconfig",
			finalizer: FluentdConfigFinalizer,
			reconcile: func(r *LoggingReconciler, ctx context.Context, logging *loggingv1beta1.Logging, external bool) (bool, error) {
				var fluentdConfig *loggingv1beta1.FluentdConfig
				if external {
					fluentdConfig = &loggingv1beta1.FluentdConfig{ObjectMeta: metav1.ObjectMeta{Name: "external", Namespace: "default"}}
				}
				return r.fluentdConfigFinalizer(ctx, logging, fluentdConfig)
			},
		},
		{
			name:      "syslogngconfig",
			finalizer: SyslogNGConfigFinalizer,
			reconcile: func(r *LoggingReconciler, ctx context.Context, logging *loggingv1beta1.Logging, external bool) (bool, error) {
				var syslogNGConfig *loggingv1beta1.SyslogNGConfig
				if external {
					syslogNGConfig = &loggingv1beta1.SyslogNGConfig{ObjectMeta: metav1.ObjectMeta{Name: "external", Namespace: "default"}}
				}
				return r.syslogNGConfigFinalizer(ctx, logging, syslogNGConfig)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			if err := loggingv1beta1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}

			logging := &loggingv1beta1.Logging{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: loggingv1beta1.LoggingSpec{
					LoggingRef:       "test",
					ControlNamespace: "default",
				},
			}
			recorder := &recordingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(logging).Build()}
			r := NewLoggingReconciler(recorder, nil, logr.Discard())

			// Reconcile calls SetDefaults on the object read from the API, so the
			// in-memory object differs from the stored one. The finalizer patch
			// must not carry those in-memory defaults into the API object.
			inMemory := &loggingv1beta1.Logging{}
			if err := recorder.Get(ctx, client.ObjectKeyFromObject(logging), inMemory); err != nil {
				t.Fatal(err)
			}
			clusterDomain := "cluster.local"
			inMemory.Spec.ClusterDomain = &clusterDomain
			inMemory.Spec.FluentdSpec = &loggingv1beta1.FluentdSpec{}

			if _, err := tt.reconcile(r, ctx, inMemory, true); err != nil {
				t.Fatalf("adding finalizer: %v", err)
			}
			assertFinalizerRequest(t, recorder, tt.finalizer)
			assertStoredLogging(t, recorder, logging, tt.finalizer)

			if _, err := tt.reconcile(r, ctx, inMemory, false); err != nil {
				t.Fatalf("removing finalizer: %v", err)
			}
			assertFinalizerRequest(t, recorder, "")
			assertStoredLogging(t, recorder, logging, "")
		})
	}
}

// assertFinalizerRequest checks that the last request was a merge patch carrying
// only metadata.finalizers and no spec, then clears the recording.
func assertFinalizerRequest(t *testing.T, recorder *recordingClient, finalizer string) {
	t.Helper()
	if len(recorder.requests) != 1 {
		t.Fatalf("expected 1 request, got %d: %+v", len(recorder.requests), recorder.requests)
	}
	req := recorder.requests[0]
	recorder.requests = nil

	if req.operation != "patch" || req.patchType != types.MergePatchType {
		t.Fatalf("expected a merge patch, got %s %s", req.operation, req.patchType)
	}

	var body map[string]any
	if err := json.Unmarshal(req.body, &body); err != nil {
		t.Fatal(err)
	}
	for key := range body {
		if key != "metadata" {
			t.Errorf("patch body contains %q, want only metadata: %s", key, req.body)
		}
	}
	metadata, ok := body["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("patch body has no metadata: %s", req.body)
	}
	for key := range metadata {
		if key != "finalizers" {
			t.Errorf("patch body metadata contains %q, want only finalizers: %s", key, req.body)
		}
	}

	var finalizers []string
	if raw, ok := metadata["finalizers"]; ok && raw != nil {
		for _, f := range raw.([]any) {
			finalizers = append(finalizers, f.(string))
		}
	}
	if finalizer == "" && len(finalizers) != 0 {
		t.Errorf("expected finalizers to be removed, patch has %v: %s", finalizers, req.body)
	}
	if finalizer != "" && (len(finalizers) != 1 || finalizers[0] != finalizer) {
		t.Errorf("expected finalizers %v, patch has %v: %s", []string{finalizer}, finalizers, req.body)
	}
}

// assertStoredLogging checks the functional result: the finalizer changed and the
// in-memory defaults did not reach the API object.
func assertStoredLogging(t *testing.T, recorder *recordingClient, logging *loggingv1beta1.Logging, finalizer string) {
	t.Helper()
	stored := &loggingv1beta1.Logging{}
	if err := recorder.Get(context.Background(), client.ObjectKeyFromObject(logging), stored); err != nil {
		t.Fatal(err)
	}
	if finalizer == "" {
		if len(stored.Finalizers) != 0 {
			t.Errorf("stored finalizers = %v, want none", stored.Finalizers)
		}
	} else if len(stored.Finalizers) != 1 || stored.Finalizers[0] != finalizer {
		t.Errorf("stored finalizers = %v, want %v", stored.Finalizers, []string{finalizer})
	}
	if stored.Spec.ClusterDomain != nil || stored.Spec.FluentdSpec != nil {
		t.Errorf("stored spec was written from the in-memory defaults: %+v", stored.Spec)
	}
}
