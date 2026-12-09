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

package syslogng

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/cisco-open/operator-tools/pkg/typeoverride"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/logging-operator/pkg/resources/kubetool"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

func newStatefulSetReconciler(spec *v1beta1.SyslogNGSpec, c client.Client) *Reconciler {
	spec.SetDefaults()
	return &Reconciler{
		Logging: &v1beta1.Logging{
			Name: "test",
			Spec: v1beta1.LoggingSpec{ControlNamespace: "default"},
		},
		syslogNGSpec:              spec,
		GenericResourceReconciler: reconciler.NewGenericReconciler(c, logr.Discard(), reconciler.ReconcilerOpts{}),
	}
}

func TestStatefulSetKeepsExternallyManagedReplicas(t *testing.T) {
	tests := []struct {
		name             string
		overrideReplicas *int32
		currentReplicas  *int32
		expected         *int32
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
			name:             "replicas from the overrides still win over the current count",
			overrideReplicas: new(int32(2)),
			currentReplicas:  new(int32(4)),
			expected:         new(int32(2)),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := &v1beta1.SyslogNGSpec{}
			if test.overrideReplicas != nil {
				spec.StatefulSetOverrides = &typeoverride.StatefulSet{
					Spec: typeoverride.StatefulSetSpec{Replicas: test.overrideReplicas},
				}
			}
			r := newStatefulSetReconciler(spec, nil)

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

// an update after an external scale-out must keep the replicas and still apply the change
func TestStatefulSetUpdateAfterExternalScaleKeepsReplicas(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))
	c := fake.NewClientBuilder().WithScheme(scheme).Build()
	ctx := context.Background()

	r := newStatefulSetReconciler(&v1beta1.SyslogNGSpec{}, c)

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

	r.syslogNGSpec.StatefulSetOverrides = &typeoverride.StatefulSet{
		Spec: typeoverride.StatefulSetSpec{Template: typeoverride.PodTemplateSpec{
			ObjectMeta: typeoverride.ObjectMeta{Annotations: map[string]string{"rollout": "1"}},
		}},
	}
	object, state, err = r.statefulset()
	require.NoError(t, err)
	_, err = r.ReconcileResource(object, state)
	require.NoError(t, err)

	updated := &appsv1.StatefulSet{}
	require.NoError(t, c.Get(ctx, key, updated))
	require.Equal(t, new(int32(4)), updated.Spec.Replicas)
	require.Equal(t, "1", updated.Spec.Template.Annotations["rollout"])
}

func TestConfigReloaderWatchesOutputSecret(t *testing.T) {
	c := configReloadContainer(&v1beta1.SyslogNGSpec{ConfigReloadImage: &v1beta1.BasicImageSpec{}})

	var cfg struct {
		Events struct {
			OnFileCreate map[string][]map[string]struct{ Command string } `json:"onFileCreate"`
		} `json:"events"`
	}
	require.NoError(t, json.Unmarshal([]byte(c.Args[len(c.Args)-1]), &cfg))

	onConfigChange := cfg.Events.OnFileCreate[filepath.Join(configDir, "..data")]
	onSecretChange := cfg.Events.OnFileCreate[filepath.Join(OutputSecretPath, "..data")]
	require.Len(t, onSecretChange, 2)
	require.Equal(t, onConfigChange[1]["exec"].Command, onSecretChange[1]["exec"].Command,
		"an output secret change must run the same reload command as a config change")

	mount := kubetool.FindVolumeMountByName(c.VolumeMounts, outputSecretName)
	require.NotNil(t, mount)
	require.Equal(t, OutputSecretPath, mount.MountPath)
}
