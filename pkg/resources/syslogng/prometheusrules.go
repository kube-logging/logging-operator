// Copyright © 2022 Cisco Systems, Inc. and/or its affiliates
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
	"fmt"
	"maps"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	v1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"

	prometheus_operator "github.com/kube-logging/logging-operator/pkg/resources/prometheus-operator"
)

func (r *Reconciler) prometheusRules() (runtime.Object, reconciler.DesiredState, error) {
	obj := &v1.PrometheusRule{
		ObjectMeta: r.SyslogNGObjectMeta(ServiceName+"-metrics", ComponentSyslogNG),
	}
	state := reconciler.StateAbsent

	if r.syslogNGSpec.Metrics != nil && r.syslogNGSpec.Metrics.IsEnabled() && r.syslogNGSpec.Metrics.PrometheusRules {
		maps.Copy(obj.Labels, r.syslogNGSpec.Metrics.PrometheusRulesLabels)
		nsJobLabel := fmt.Sprintf(`job="%s", namespace="%s"`, obj.Name, obj.Namespace)
		state = reconciler.StatePresent
		const ruleGroupName = "syslog-ng"

		builtInRules := []v1.Rule{
			{
				Alert: "SyslogNGNodeDown",
				Expr:  intstr.FromString(fmt.Sprintf("up{%s} == 0", nsJobLabel)),
				For:   prometheus_operator.Duration("10m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     `Syslog-NG cannot be scraped`,
					"description": `Prometheus could not scrape "{{ $labels.job }}" for more than 30 minutes.`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGNodeDown"),
				},
			},
			{
				Alert: "SyslogNGQueueLength",
				Expr:  intstr.FromString(fmt.Sprintf("max(syslogng_memory_queue_events{%s}) / max(syslogng_memory_queue_capacity{%s}) > 0.3", nsJobLabel, nsJobLabel)),
				For:   prometheus_operator.Duration("1m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "warning",
				},
				Annotations: map[string]string{
					"summary":     `syslog-ng node are failing`,
					"description": `Syslog-ng queue usage is above 30%. Current value is "{{ $value }}".`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGQueueLength"),
				},
			},
			{
				Alert: "SyslogNGQueueLength",
				Expr:  intstr.FromString(fmt.Sprintf("max(syslogng_memory_queue_events{%s}) / max(syslogng_memory_queue_capacity{%s}) > 0.5", nsJobLabel, nsJobLabel)),
				For:   prometheus_operator.Duration("1m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     `Syslog-NG nodes buffer queue length are critical`,
					"description": `Syslog-ng queue usage is above 50%. Current value is "{{ $value }}".`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGQueueLength"),
				},
			},
			{
				Alert: "SyslogNGRecordsCountsHigh",
				Expr:  intstr.FromString(fmt.Sprintf("sum(rate(syslogng_output_events_total{%[1]s}[5m])) by (job,pod,namespace) > (3 * sum(rate(syslogng_output_events_total{%[1]s}[15m])) by (job,pod,namespace))", nsJobLabel)),
				For:   prometheus_operator.Duration("1m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     `syslog-ng records count are critical`,
					"description": `In the last 5m, records counts increased 3 times, comparing to the latest 15 min.`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGRecordsCountsHigh"),
				},
			},
			{
				Alert: "SyslogNGRetry",
				Expr:  intstr.FromString(fmt.Sprintf("max(syslogng_output_event_retries_total{%s}) > 0", nsJobLabel)),
				For:   prometheus_operator.Duration("20m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "warning",
				},
				Annotations: map[string]string{
					"summary":     `Syslog-NG retry count has been "{{ $value }}" for the last 10 minutes.`,
					"description": `Syslog-NG retry count has been "{{ $value }}" for the last 10 minutes.`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGRetry"),
				},
			},
			{
				Alert: "SyslogNGOutputError",
				Expr:  intstr.FromString(fmt.Sprintf("increase(syslogng_output_events_total{%s,result=\"dropped\"}[10m]) > 0", nsJobLabel)),
				For:   prometheus_operator.Duration("1s"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "warning",
				},
				Annotations: map[string]string{
					"summary":     `There have been syslog-ng output error(s) for the last 10 minutes.`,
					"description": `Syslog-NG output error count is "{{ $value }}" for the last 10 minutes.`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGOutputError"),
				},
			},
			{
				Alert: "SyslogNGPredictedBufferGrowth",
				Expr:  intstr.FromString(fmt.Sprintf("predict_linear(syslogng_memory_queue_memory_usage_bytes{%[1]s}[10m], 600) > syslogng_memory_queue_memory_usage_bytes{%[1]s}", nsJobLabel)),
				For:   prometheus_operator.Duration("10m"),
				Labels: map[string]string{
					"rulegroup": ruleGroupName,
					"service":   "syslog-ng",
					"severity":  "warning",
				},
				Annotations: map[string]string{
					"summary":     `Syslog-NG buffer size prediction warning.`,
					"description": `Syslog-NG buffer trending watcher.`,
					"runbook_url": prometheus_operator.RunbookURL("SyslogNGPredictedBufferGrowth"),
				},
			},
		}

		rules := builtInRules
		if r.syslogNGSpec.Metrics.PrometheusRulesOverride != nil {
			for _, o := range r.syslogNGSpec.Metrics.PrometheusRulesOverride {
				rules = o.ListOverride(rules)
			}
		}
		obj.Spec.Groups = []v1.RuleGroup{
			{
				Name:  ruleGroupName,
				Rules: rules,
			},
		}
	}
	return obj, state, nil
}
