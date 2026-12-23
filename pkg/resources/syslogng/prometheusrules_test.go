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
	"testing"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/require"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

// The retry metric is a counter that never goes back to 0 while syslog-ng runs, so the alert has to
// look at its increase. Otherwise a single retry keeps it firing until the pod restarts.
func TestRetryAlertUsesIncrease(t *testing.T) {
	metricsEnabled := true
	r := &Reconciler{
		Logging: &v1beta1.Logging{
			Name: "test",
			Spec: v1beta1.LoggingSpec{ControlNamespace: "default"},
		},
		syslogNGSpec: &v1beta1.SyslogNGSpec{
			Metrics: &v1beta1.Metrics{Enabled: &metricsEnabled, PrometheusRules: true},
		},
	}

	object, _, err := r.prometheusRules()
	require.NoError(t, err)

	rule, ok := object.(*monitoringv1.PrometheusRule)
	require.True(t, ok)
	require.Len(t, rule.Spec.Groups, 1)

	for _, builtIn := range rule.Spec.Groups[0].Rules {
		if builtIn.Alert == "SyslogNGRetry" {
			require.Equal(t,
				`increase(syslogng_output_event_retries_total{job="test-syslog-ng-metrics", namespace="default"}[10m]) > 0`,
				builtIn.Expr.String())
			return
		}
	}
	require.Fail(t, "SyslogNGRetry not found")
}
