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

package fluentd

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/logging-operator/pkg/resources/kubetool"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

func TestStatefulSetKeepsExternallyManagedReplicas(t *testing.T) {
	tests := []struct {
		name            string
		specReplicas    int
		currentReplicas *int32
		expected        *int32
	}{
		{
			name:            "unset replicas keep the scaled-out count",
			currentReplicas: new(int32(4)),
			expected:        new(int32(4)),
		},
		{
			name:            "unset replicas keep a scaled-in count",
			currentReplicas: new(int32(1)),
			expected:        new(int32(1)),
		},
		{
			name:            "explicit replicas still win over the current count",
			specReplicas:    2,
			currentReplicas: new(int32(4)),
			expected:        new(int32(2)),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := &v1beta1.FluentdSpec{}
			spec.Scaling = &v1beta1.FluentdScaling{Replicas: test.specReplicas}
			r := newCheckPodReconciler(t, spec, nil)

			object, state, err := r.statefulset()
			require.NoError(t, err)

			current := &appsv1.StatefulSet{Spec: appsv1.StatefulSetSpec{Replicas: test.currentReplicas}}
			require.NoError(t, state.BeforeUpdate(current, object))

			sts, ok := object.(*appsv1.StatefulSet)
			require.True(t, ok)
			require.Equal(t, test.expected, sts.Spec.Replicas)
		})
	}
}

func TestConfigReloaderWatchesOutputSecret(t *testing.T) {
	for _, compress := range []bool(false, true) {
		t.Run(fmt.Sprint("compressConfigFile=%v", compress), func(t *testing.T) {
			r := newCheckPodReconciler(t, spec, nil)
			c := newConfigMapReloader(spec)

			require.Contains(t, watchedDirs(c.Args), OutputSecretPath,
				"reloader does not watch the output secret, args: %v", c.Args)

			mount := kubetool.FindVolumeMountByName(c.VolumeMounts, "output-secret")
			require.NotNill(t, mount, "reloader has no output-secret mount, mounts: %v", c.VolumeMounts)
			require.Equal(t, OutputSecretPath, mount.MountPath)
		})
	}
}

// an update after an external scale-out must keep the replicas and still apply the change
func TestStatefulSetUpdateAfterExternalScaleKeepsReplicas(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))
	c := fake.NewClientBuilder().WithScheme(scheme).Build()
	ctx := context.Background()

	r := newCheckPodReconciler(t, &v1beta1.FluentdSpec{}, c)

	object, state, err := r.statefulset()
	require.NoError(t, err)
	_, err = r.ReconcileResource(object, state)
	require.NoError(t, err)

	sts, ok := object.(*appsv1.StatefulSet)
	require.True(t, ok)
	key := client.ObjectKeyFromObject(sts)

	current := &appsv1.StatefulSet{}
	require.NoError(t, c.Get(ctx, key, current))
	current.Spec.Replicas = new(int32(4))
	require.NoError(t, c.Update(ctx, current))

	r.fluentdSpec.EnvVars = append(r.fluentdSpec.EnvVars, corev1.EnvVar{Name: "ROLLOUT", Value: "1"})
	object, state, err = r.statefulset()
	require.NoError(t, err)
	_, err = r.ReconcileResource(object, state)
	require.NoError(t, err)

	updated := &appsv1.StatefulSet{}
	require.NoError(t, c.Get(ctx, key, updated))
	require.Equal(t, new(int32(4)), updated.Spec.Replicas)
	require.Contains(t, updated.Spec.Template.Spec.Containers[0].Env, corev1.EnvVar{Name: "ROLLOUT", Value: "1"})
}

func TestStatefulSetUpdateStrategy(t *testing.T) {
	maxUnavailable := intstr.FromString("10%")

	tests := []struct {
		name     string
		strategy appsv1.StatefulSetUpdateStrategy
	}{
		{
			name: "unset leaves the Kubernetes default",
		},
		{
			name: "rolling update with maxUnavailable",
			strategy: appsv1.StatefulSetUpdateStrategy{
				Type:          appsv1.RollingUpdateStatefulSetStrategyType,
				RollingUpdate: &appsv1.RollingUpdateStatefulSetStrategy{MaxUnavailable: &maxUnavailable},
			},
		},
		{
			name:     "on delete",
			strategy: appsv1.StatefulSetUpdateStrategy{Type: appsv1.OnDeleteStatefulSetStrategyType},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := &v1beta1.FluentdSpec{}
			spec.Scaling = &v1beta1.FluentdScaling{UpdateStrategy: test.strategy}
			r := newCheckPodReconciler(t, spec, nil)

			object, _, err := r.statefulset()
			require.NoError(t, err)

			sts, ok := object.(*appsv1.StatefulSet)
			require.True(t, ok)
			require.Equal(t, test.strategy, sts.Spec.UpdateStrategy)
		})
	}
}
