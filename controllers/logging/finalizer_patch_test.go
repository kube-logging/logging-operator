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
	"os"
	"path/filepath"
	"testing"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	loggingv1beta1 "github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

// recordingClient records what the reconciler sends to the API server. The fake
// client does not model server-side apply field ownership, so the regression test
// asserts the request shape instead: a finalizer change must be a merge patch that
// carries metadata.finalizers plus the resourceVersion precondition, and no spec
// or status fields.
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

type configFinalizerCase struct {
	name      string
	finalizer string
	reconcile func(*LoggingReconciler, context.Context, *loggingv1beta1.Logging, bool) (bool, error)
}

// configFinalizerCases returns one case per config finalizer branch under test.
func configFinalizerCases() []configFinalizerCase {
	return []configFinalizerCase{
		{
			name:      "fluentdconfig",
			finalizer: FluentdConfigFinalizer,
			reconcile: func(r *LoggingReconciler, ctx context.Context, logging *loggingv1beta1.Logging, external bool) (bool, error) {
				var fluentdConfig *loggingv1beta1.FluentdConfig
				if external {
					fluentdConfig = &loggingv1beta1.FluentdConfig{Name: "external", Namespace: "default"}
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
					syslogNGConfig = &loggingv1beta1.SyslogNGConfig{Name: "external", Namespace: "default"}
				}
				return r.syslogNGConfigFinalizer(ctx, logging, syslogNGConfig)
			},
		},
	}
}

func TestConfigFinalizerPatchesOnlyFinalizers(t *testing.T) {
	for _, tt := range configFinalizerCases() {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			if err := loggingv1beta1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}

			logging := &loggingv1beta1.Logging{
				Name: "test", Namespace: "default",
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
// only metadata.finalizers plus the resourceVersion precondition and no spec or
// status, then clears the recording.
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
		if key != "finalizers" && key != "resourceVersion" {
			t.Errorf("patch body metadata contains %q, want only finalizers and resourceVersion: %s", key, req.body)
		}
	}
	if rv, _ := metadata["resourceVersion"].(string); rv == "" {
		t.Errorf("patch body has no resourceVersion precondition: %s", req.body)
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

// TestConfigFinalizerPatchConflict checks the resourceVersion precondition on the
// finalizer patches: patching from a stale copy must be rejected with a conflict
// instead of replacing metadata.finalizers, which would silently drop a finalizer
// added concurrently by another controller. The fake client does not enforce
// resourceVersion, so this test runs against envtest.
func TestConfigFinalizerPatchConflict(t *testing.T) {
	assets := os.Getenv("ENVTEST_BINARY_ASSETS")
	if assets == "" {
		assets = os.Getenv("KUBEBUILDER_ASSETS")
	}
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		BinaryAssetsDirectory: assets,
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("starting envtest: %v", err)
	}
	defer func() {
		if err := env.Stop(); err != nil {
			t.Errorf("stopping envtest: %v", err)
		}
	}()

	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := loggingv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatal(err)
	}

	const (
		namespace      = "finalizer-conflict"
		otherFinalizer = "example.com/other-controller"
	)
	if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}); err != nil {
		t.Fatal(err)
	}

	r := NewLoggingReconciler(c, nil, logr.Discard())
	for _, tt := range configFinalizerCases() {
		t.Run(tt.name, func(t *testing.T) {
			logging := &loggingv1beta1.Logging{
				ObjectMeta: metav1.ObjectMeta{Name: tt.name, Namespace: namespace},
				Spec: loggingv1beta1.LoggingSpec{
					LoggingRef:       tt.name,
					ControlNamespace: namespace,
				},
			}
			if err := c.Create(ctx, logging); err != nil {
				t.Fatal(err)
			}

			stale := &loggingv1beta1.Logging{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(logging), stale); err != nil {
				t.Fatal(err)
			}

			// Another controller adds its finalizer after our copy was made.
			concurrent := stale.DeepCopy()
			controllerutil.AddFinalizer(concurrent, otherFinalizer)
			if err := c.Update(ctx, concurrent); err != nil {
				t.Fatal(err)
			}

			if _, err := tt.reconcile(r, ctx, stale, true); !apierrors.IsConflict(err) {
				t.Fatalf("expected a conflict patching with the stale copy, got %v", err)
			}

			// A retry with a fresh copy adds our finalizer next to the other one.
			fresh := &loggingv1beta1.Logging{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(logging), fresh); err != nil {
				t.Fatal(err)
			}
			if _, err := tt.reconcile(r, ctx, fresh, true); err != nil {
				t.Fatalf("adding finalizer after conflict: %v", err)
			}

			stored := &loggingv1beta1.Logging{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(logging), stored); err != nil {
				t.Fatal(err)
			}
			if !controllerutil.ContainsFinalizer(stored, tt.finalizer) || !controllerutil.ContainsFinalizer(stored, otherFinalizer) {
				t.Fatalf("stored finalizers = %v, want %q and %q", stored.Finalizers, tt.finalizer, otherFinalizer)
			}
		})
	}
}
