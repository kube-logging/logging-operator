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

package hosttailer

import (
	"testing"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/kube-logging/logging-operator/pkg/sdk/extensions/api/v1alpha1"
)

func TestDaemonSetMetrics(t *testing.T) {
	metricsPort := func(name string, port int32) []corev1.ContainerPort {
		return []corev1.ContainerPort{{Name: name, ContainerPort: port, Protocol: corev1.ProtocolTCP}}
	}

	tests := []struct {
		name          string
		metrics       *v1alpha1.HostTailerMetrics
		auditDisabled bool
		expectedPorts map[string][]corev1.ContainerPort
		expectedArgs  map[string][]string
	}{
		{
			name:          "metrics unset",
			expectedPorts: map[string][]corev1.ContainerPort{"audit": nil, "app": nil, "kubelet": nil},
		},
		{
			name:    "each tailer gets its own port",
			metrics: &v1alpha1.HostTailerMetrics{Port: 2020},
			expectedPorts: map[string][]corev1.ContainerPort{
				"audit":   metricsPort("metrics-2020", 2020),
				"app":     metricsPort("metrics-2021", 2021),
				"kubelet": metricsPort("metrics-2022", 2022),
			},
			expectedArgs: map[string][]string{
				"audit":   {"-H", "-P", "2020"},
				"app":     {"-H", "-P", "2021"},
				"kubelet": {"-H", "-P", "2022"},
			},
		},
		{
			name:          "disabling a tailer does not move the others",
			metrics:       &v1alpha1.HostTailerMetrics{Port: 2020},
			auditDisabled: true,
			expectedPorts: map[string][]corev1.ContainerPort{
				"app":     metricsPort("metrics-2021", 2021),
				"kubelet": metricsPort("metrics-2022", 2022),
			},
			expectedArgs: map[string][]string{
				"app":     {"-H", "-P", "2021"},
				"kubelet": {"-H", "-P", "2022"},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := v1alpha1.HostTailerSpec{
				FileTailers: []v1alpha1.FileTailer{
					{Name: "audit", Path: "/var/log/audit/audit.log", Disabled: test.auditDisabled},
					{Name: "app", Path: "/var/log/app/app.log"},
				},
				SystemdTailers: []v1alpha1.SystemdTailer{{Name: "kubelet", SystemdFilter: "kubelet.service"}},
				Metrics:        test.metrics,
			}
			h := New(nil, logr.Discard(), reconciler.ReconcilerOpts{}, v1alpha1.HostTailer{Spec: spec})

			object, state, err := h.Run()
			require.NoError(t, err)
			require.Equal(t, reconciler.StatePresent, state)

			ports := map[string][]corev1.ContainerPort{}
			for _, container := range object.(*appsv1.DaemonSet).Spec.Template.Spec.Containers {
				ports[container.Name] = container.Ports
				if test.metrics == nil {
					require.NotContains(t, container.Command, "-H")
					continue
				}
				require.Equal(t, test.expectedArgs[container.Name], container.Command[len(container.Command)-3:])
			}
			require.Equal(t, test.expectedPorts, ports)
		})
	}
}
