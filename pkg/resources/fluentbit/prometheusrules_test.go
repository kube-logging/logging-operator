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

package fluentbit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	v1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"

	prometheus_operator "github.com/kube-logging/logging-operator/pkg/resources/prometheus-operator"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

func TestBuiltInPrometheusRulesLinkExistingRunbooks(t *testing.T) {
	enabled := true
	logging := &v1beta1.Logging{
		Name: "test",
		Spec: v1beta1.LoggingSpec{ControlNamespace: "default"},
	}
	r := &Reconciler{
		Logging: logging,
		fluentbitSpec: &v1beta1.FluentbitSpec{
			Metrics:             &v1beta1.Metrics{Enabled: &enabled, PrometheusRules: true},
			BufferVolumeMetrics: &v1beta1.Metrics{Enabled: &enabled, PrometheusRules: true},
		},
		nameProvider: NewLegacyFluentbitNameProvider(logging),
	}

	for _, generate := range []func() (runtime.Object, reconciler.DesiredState, error){r.prometheusRules, r.bufferVolumePrometheusRules} {
		object, _, err := generate()
		require.NoError(t, err)
		rule, ok := object.(*v1.PrometheusRule)
		require.True(t, ok)
		require.NotEmpty(t, rule.Spec.Groups)
		for _, group := range rule.Spec.Groups {
			require.NotEmpty(t, group.Rules)
			for _, alert := range group.Rules {
				url := alert.Annotations["runbook_url"]
				require.Equal(t, prometheus_operator.RunbookURL(alert.Alert), url, alert.Alert)
				runbook := filepath.Join("..", "..", "..", "docs", "runbooks", strings.TrimPrefix(url, prometheus_operator.RunbookBaseURL))
				_, err := os.Stat(runbook)
				require.NoError(t, err, "missing runbook for %s", alert.Alert)
			}
		}
	}
}
