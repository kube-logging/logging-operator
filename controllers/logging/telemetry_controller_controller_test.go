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
	"testing"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	loggingv1beta1 "github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

// The finalizer patch removed the whole-object Update that used to store the
// defaulted spec.routeConfig, so a Logging without spec.routeConfig must be
// handled without a nil pointer dereference.
func TestTelemetryControllerReconcileWithoutRouteConfig(t *testing.T) {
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
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(logging).Build()
	r := NewTelemetryControllerReconciler(c, logr.Discard())

	req := reconcile.Request{Name: "test", Namespace: "default"}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
}
