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
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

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
