// Copyright © 2023 Kube logging authors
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

package prometheus_operator

import (
	"strings"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
)

// RunbookBaseURL is where the runbooks of the built-in PrometheusRule alerts are published.
const RunbookBaseURL = "https://github.com/kube-logging/logging-operator/blob/master/docs/runbooks/"

// RunbookURL returns the runbook link of a built-in alert, used as its runbook_url annotation.
func RunbookURL(alert string) string {
	return RunbookBaseURL + strings.ToLower(alert) + ".md"
}

func Duration(duration string) *monitoringv1.Duration {
	d := monitoringv1.Duration(duration)
	return &d
}
