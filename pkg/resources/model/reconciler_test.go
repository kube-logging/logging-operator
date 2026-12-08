// Copyright © 2024 Kube logging authors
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

package model

import (
	"context"
	"slices"
	"testing"

	"github.com/cisco-open/operator-tools/pkg/secret"
	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/filter"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/output"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/plugins"
)

type stubSecretLoaderFactory struct {
	client client.Client
}

func (f stubSecretLoaderFactory) OutputSecretLoaderForNamespace(namespace string) secret.SecretLoader {
	return secret.NewSecretLoader(f.client, namespace, "", &secret.MountSecrets{})
}

// Regression: a ClusterOutput referenced only by Logging.spec.defaultFlow.globalOutputRefs
// is rendered into the fluentd config by FlowForDefaultFlow, but the validation reconciler
// reported it as inactive because it only looked at Flow and ClusterFlow references.
func TestValidationReconciler_DefaultFlowRef(t *testing.T) {
	tests := []struct {
		name       string
		outputSpec v1beta1.OutputSpec
		refs       []string
		want       bool
	}{
		{
			name:       "valid output becomes active",
			outputSpec: v1beta1.OutputSpec{NullOutputConfig: output.NewNullOutputConfig()},
			refs:       []string{"general"},
			want:       true,
		},
		{
			// Same semantics as the flow and clusterflow loops: no target configured is a problem
			name:       "output with problems stays inactive",
			outputSpec: v1beta1.OutputSpec{},
			refs:       []string{"general"},
			want:       false,
		},
		{
			name:       "unreferenced output stays inactive",
			outputSpec: v1beta1.OutputSpec{NullOutputConfig: output.NewNullOutputConfig()},
			refs:       []string{"other"},
			want:       false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clusterOutput := v1beta1.ClusterOutput{
				Name: "general", Namespace: "test",
				Spec: v1beta1.ClusterOutputSpec{OutputSpec: tt.outputSpec},
			}
			logging := loggingFor()
			logging.Spec.DefaultFlowSpec = &v1beta1.DefaultFlowSpec{GlobalOutputRefs: tt.refs}

			scheme := runtime.NewScheme()
			if err := v1beta1.AddToScheme(scheme); err != nil {
				t.Fatalf("add to scheme: %v", err)
			}
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(&clusterOutput, &logging).
				WithStatusSubresource(&clusterOutput, &logging).
				Build()

			res := LoggingResources{
				Logging: logging,
				Fluentd: FluentdLoggingResources{ClusterOutputs: ClusterOutputs{clusterOutput}},
			}

			reconcile := NewValidationReconciler(cl, res, stubSecretLoaderFactory{client: cl}, logr.Discard())
			if _, err := reconcile(context.Background()); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			active := res.Fluentd.ClusterOutputs[0].Status.Active
			if got := active != nil && *active; got != tt.want {
				t.Errorf("Status.Active = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidationReconciler_MetricsPortOverlap(t *testing.T) {
	const wantProblem = "metrics ports 24231-24244 of 14 fluentd worker(s) overlap with port 24240, set metrics.port to a free range"
	overlapping := v1beta1.FluentdSpec{Port: 24240, Workers: 14, Metrics: &v1beta1.Metrics{Port: 24231}}

	scheme := runtime.NewScheme()
	if err := v1beta1.AddToScheme(scheme); err != nil {
		t.Fatalf("add to scheme: %v", err)
	}

	t.Run("inline fluentd", func(t *testing.T) {
		logging := loggingFor()
		logging.Spec.FluentdSpec = overlapping.DeepCopy()
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(&logging).
			WithStatusSubresource(&logging).
			Build()

		reconcile := NewValidationReconciler(cl, LoggingResources{Logging: logging}, stubSecretLoaderFactory{client: cl}, logr.Discard())
		if _, err := reconcile(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var got v1beta1.Logging
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(&logging), &got); err != nil {
			t.Fatalf("get logging: %v", err)
		}
		if !slices.Contains(got.Status.Problems, wantProblem) || got.Status.ProblemsCount != len(got.Status.Problems) {
			t.Errorf("Logging status problems = %q (count %d), want %q", got.Status.Problems, got.Status.ProblemsCount, wantProblem)
		}
	})

	t.Run("detached fluentd config", func(t *testing.T) {
		logging := loggingFor()
		fluentdConfig := v1beta1.FluentdConfig{
			Name: "fluentd", Namespace: "test",
			Spec:   overlapping,
			Status: v1beta1.FluentdConfigStatus{Problems: []string{"stale problem"}, ProblemsCount: 1},
		}
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(&logging, &fluentdConfig).
			WithStatusSubresource(&logging, &fluentdConfig).
			Build()

		res := LoggingResources{Logging: logging, Fluentd: FluentdLoggingResources{Configuration: &fluentdConfig}}
		reconcile := NewValidationReconciler(cl, res, stubSecretLoaderFactory{client: cl}, logr.Discard())
		if _, err := reconcile(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var got v1beta1.FluentdConfig
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(&fluentdConfig), &got); err != nil {
			t.Fatalf("get fluentdconfig: %v", err)
		}
		if !slices.Equal(got.Status.Problems, []string{wantProblem}) || got.Status.ProblemsCount != 1 {
			t.Errorf("FluentdConfig status problems = %q (count %d), want [%q]", got.Status.Problems, got.Status.ProblemsCount, wantProblem)
		}
	})
}

// fluent-plugin-detect-exceptions is not multi-worker ready, so fluentd refuses to start
// when a flow uses it with more than one worker.
func TestValidationReconciler_DetectExceptionsMultiWorker(t *testing.T) {
	tests := []struct {
		name        string
		workers     int32
		filters     []v1beta1.Filter
		wantProblem bool
	}{
		{
			name:        "detectExceptions with multiple workers",
			workers:     2,
			filters:     []v1beta1.Filter{{DetectExceptions: &filter.DetectExceptions{}}},
			wantProblem: true,
		},
		{
			name:    "detectExceptions with a single worker",
			workers: 1,
			filters: []v1beta1.Filter{{DetectExceptions: &filter.DetectExceptions{}}},
		},
		{
			name:    "other filters with multiple workers",
			workers: 2,
			filters: []v1beta1.Filter{{StdOut: &filter.StdOutFilterConfig{}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clusterOutput := v1beta1.ClusterOutput{
				Name: "general", Namespace: "test",
				Spec: v1beta1.ClusterOutputSpec{OutputSpec: v1beta1.OutputSpec{NullOutputConfig: output.NewNullOutputConfig()}},
			}
			clusterFlow := v1beta1.ClusterFlow{
				Name: "clusterflow", Namespace: "test",
				Spec: v1beta1.ClusterFlowSpec{Filters: tt.filters, GlobalOutputRefs: []string{"general"}},
			}
			flow := v1beta1.Flow{
				Name: "flow", Namespace: "test",
				Spec: v1beta1.FlowSpec{Filters: tt.filters, GlobalOutputRefs: []string{"general"}},
			}
			logging := loggingFor()
			logging.Spec.FluentdSpec = &v1beta1.FluentdSpec{Workers: tt.workers}

			scheme := runtime.NewScheme()
			if err := v1beta1.AddToScheme(scheme); err != nil {
				t.Fatalf("add to scheme: %v", err)
			}
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(&clusterOutput, &clusterFlow, &flow, &logging).
				WithStatusSubresource(&clusterOutput, &clusterFlow, &flow, &logging).
				Build()

			res := LoggingResources{
				Logging: logging,
				Fluentd: FluentdLoggingResources{
					ClusterOutputs: ClusterOutputs{clusterOutput},
					ClusterFlows:   []v1beta1.ClusterFlow{clusterFlow},
					Flows:          []v1beta1.Flow{flow},
				},
			}

			reconcile := NewValidationReconciler(cl, res, stubSecretLoaderFactory{client: cl}, logr.Discard())
			if _, err := reconcile(context.Background()); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for kind, status := range map[string]v1beta1.FlowStatus{
				"ClusterFlow": res.Fluentd.ClusterFlows[0].Status,
				"Flow":        res.Fluentd.Flows[0].Status,
			} {
				got := slices.Contains(status.Problems, plugins.ErrDetectExceptionsMultiWorker.Error())
				if got != tt.wantProblem {
					t.Errorf("%s problems = %v, want detectExceptions problem: %v", kind, status.Problems, tt.wantProblem)
				}
			}
		})
	}
}

// Global filters and the default flow cannot be skipped like flows, so the problem is reported on the Logging.
func TestValidationReconciler_DetectExceptionsMultiWorkerLoggingProblems(t *testing.T) {
	detectExceptions := []v1beta1.Filter{{DetectExceptions: &filter.DetectExceptions{}}}
	globalFiltersProblem := "spec.globalFilters: " + plugins.ErrDetectExceptionsMultiWorker.Error()
	defaultFlowProblem := "spec.defaultFlow.filters: " + plugins.ErrDetectExceptionsMultiWorker.Error()

	tests := []struct {
		name               string
		fluentdSpec        *v1beta1.FluentdSpec
		fluentdConfig      *v1beta1.FluentdConfig
		globalFilters      []v1beta1.Filter
		defaultFlowFilters []v1beta1.Filter
		wantProblems       []string
	}{
		{
			name:          "global filter with multiple workers",
			fluentdSpec:   &v1beta1.FluentdSpec{Workers: 2},
			globalFilters: detectExceptions,
			wantProblems:  []string{globalFiltersProblem},
		},
		{
			name:               "default flow filter with multiple workers",
			fluentdSpec:        &v1beta1.FluentdSpec{Workers: 2},
			defaultFlowFilters: detectExceptions,
			wantProblems:       []string{defaultFlowProblem},
		},
		{
			name: "multiple workers set on the detached FluentdConfig",
			fluentdConfig: &v1beta1.FluentdConfig{
				Name: "detached", Namespace: "test",
				Spec: v1beta1.FluentdSpec{Workers: 2},
			},
			globalFilters:      detectExceptions,
			defaultFlowFilters: detectExceptions,
			wantProblems:       []string{defaultFlowProblem, globalFiltersProblem},
		},
		{
			name:               "single worker",
			fluentdSpec:        &v1beta1.FluentdSpec{Workers: 1},
			globalFilters:      detectExceptions,
			defaultFlowFilters: detectExceptions,
		},
		{
			name:               "other filters with multiple workers",
			fluentdSpec:        &v1beta1.FluentdSpec{Workers: 2},
			globalFilters:      []v1beta1.Filter{{StdOut: &filter.StdOutFilterConfig{}}},
			defaultFlowFilters: []v1beta1.Filter{{StdOut: &filter.StdOutFilterConfig{}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logging := loggingFor()
			logging.Spec.FluentdSpec = tt.fluentdSpec
			logging.Spec.GlobalFilters = tt.globalFilters
			if tt.defaultFlowFilters != nil {
				logging.Spec.DefaultFlowSpec = &v1beta1.DefaultFlowSpec{Filters: tt.defaultFlowFilters}
			}

			objs := []client.Object{&logging}
			if tt.fluentdConfig != nil {
				objs = append(objs, tt.fluentdConfig)
			}

			scheme := runtime.NewScheme()
			if err := v1beta1.AddToScheme(scheme); err != nil {
				t.Fatalf("add to scheme: %v", err)
			}
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(objs...).
				WithStatusSubresource(objs...).
				Build()

			res := LoggingResources{
				Logging: logging,
				Fluentd: FluentdLoggingResources{Configuration: tt.fluentdConfig},
			}

			reconcile := NewValidationReconciler(cl, res, stubSecretLoaderFactory{client: cl}, logr.Discard())
			if _, err := reconcile(context.Background()); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// The reconciler works on its own copy of the Logging, so read back the patched status
			var got v1beta1.Logging
			if err := cl.Get(context.Background(), client.ObjectKeyFromObject(&logging), &got); err != nil {
				t.Fatalf("get logging: %v", err)
			}
			if !slices.Equal(got.Status.Problems, tt.wantProblems) {
				t.Errorf("Logging problems = %v, want %v", got.Status.Problems, tt.wantProblems)
			}
		})
	}
}

func Test_hasIntersection(t *testing.T) {
	type args struct {
		a []string
		b []string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "no intersection empty",
			args: args{
				a: []string{},
				b: []string{},
			},
			want: false,
		},
		{
			name: "no intersection nonempty",
			args: args{
				a: []string{"a", "b", "c"},
				b: []string{"d", "e"},
			},
			want: false,
		},
		{
			name: "has intersection",
			args: args{
				a: []string{"a", "b", "c"},
				b: []string{"b"},
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasIntersection(tt.args.a, tt.args.b); got != tt.want {
				t.Errorf("hasIntersection() = %v, want %v", got, tt.want)
			}
		})
	}
}
