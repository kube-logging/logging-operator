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

package fluentbit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"sort"
	"strings"

	"emperror.dev/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/logging-operator/pkg/resources/fluentd"
	"github.com/kube-logging/logging-operator/pkg/resources/model"
	"github.com/kube-logging/logging-operator/pkg/resources/syslogng"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

type Tenant struct {
	Name         string
	AllNamespace bool
	Namespaces   []string
}

func FindTenants(ctx context.Context, target metav1.LabelSelector, reader client.Reader) ([]Tenant, error) {
	var tenants []Tenant

	selector, err := metav1.LabelSelectorAsSelector(&target)
	if err != nil {
		return nil, errors.WrapIf(err, "logrouting targetSelector")
	}
	listOptions := &client.ListOptions{
		LabelSelector: selector,
	}
	loggingList := &v1beta1.LoggingList{}
	if err := reader.List(ctx, loggingList, listOptions); err != nil {
		return nil, errors.WrapIf(err, "listing loggings for targetSelector")
	}
	for _, l := range loggingList.Items {
		if l.Spec.RouteConfig != nil && l.Spec.RouteConfig.DisableLoggingRoute {
			continue
		}
		targetNamespaces, err := model.UniqueWatchNamespaces(ctx, reader, &l)
		if err != nil {
			return nil, err
		}
		if l.WatchAllNamespaces() {
			tenants = append(tenants, Tenant{
				Name:         l.Name,
				AllNamespace: true,
			})
		} else {
			tenants = append(tenants, Tenant{
				Name:       l.Name,
				Namespaces: targetNamespaces,
			})
		}
	}

	sort.SliceStable(tenants, func(i, j int) bool {
		return tenants[i].Name < tenants[j].Name
	})

	return tenants, nil
}

func (r *Reconciler) configureOutputsForTenants(ctx context.Context, tenants []v1beta1.Tenant, input *fluentBitConfig) error {
	var errs error
	for _, t := range tenants {
		match := fmt.Sprintf("kubernetes.%s.*", hashFromTenantName(t.Name))
		logging := &v1beta1.Logging{}
		if err := r.resourceReconciler.Client.Get(ctx, types.NamespacedName{Name: t.Name}, logging); err != nil {
			return errors.WrapIf(err, "getting logging resource")
		}

		loggingResources, err := r.loggingResourcesRepo.LoggingResourcesFor(ctx, *logging)
		if err != nil {
			errs = errors.Append(errs, errors.WrapIff(err, "querying related resources for logging %s", logging.Name))
			continue
		}

		_, fluentdSpec := loggingResources.GetFluentd()
		if fluentdSpec != nil {
			if input.FluentForwardOutput == nil {
				forwardOutput, err := r.newForwardOutput()
				if err != nil {
					return err
				}
				input.FluentForwardOutput = forwardOutput
			}
			input.FluentForwardOutput.Targets = append(input.FluentForwardOutput.Targets, forwardTargetConfig{
				Match: match,
				Host:  aggregatorEndpoint(logging, fluentd.ServiceName),
				Port:  fluentd.ServicePort,
				// The upstream file lists the Fluentd pods of the source Logging only.
				Upstream: input.FluentForwardOutput.Upstream.Enabled && t.Name == r.Logging.Name,
			})
		} else if _, syslogNGSPec := loggingResources.GetSyslogNGSpec(); syslogNGSPec != nil {
			if input.SyslogNGOutput == nil {
				input.SyslogNGOutput = newSyslogNGOutputConfig()
			}
			input.SyslogNGOutput.Targets = append(input.SyslogNGOutput.Targets, forwardTargetConfig{
				Match: match,
				Host:  aggregatorEndpoint(logging, syslogng.ServiceName),
				Port:  syslogng.ServicePort,
			})
		} else {
			// A route target without an aggregator (or a terminating source that no
			// longer has one) must not fail the whole agent. The other tenants keep
			// their forward targets (#2393). Note this only logs: the target is
			// still not recorded on the LoggingRoute status, so the only place an
			// operator sees it is the operator log.
			r.logger.Info("skipping tenant without an aggregator", "logging", t.Name)
		}
	}
	return errs
}

func (r *Reconciler) configureInputsForTenants(tenants []v1beta1.Tenant, input *fluentBitConfig) error { //nolint: unparam
	for _, t := range tenants {
		allNamespaces := len(t.Namespaces) == 0
		tenantValues := maps.Clone(input.Input.Values)
		if !allNamespaces {
			var paths []string
			for _, n := range t.Namespaces {
				paths = append(paths, fmt.Sprintf("/var/log/containers/*_%s_*.log", n))
			}
			tenantValues["Path"] = strings.Join(paths, ",")
		} else {
			tenantValues["Path"] = "/var/log/containers/*.log"
		}

		tenantValues["DB"] = fmt.Sprintf("/tail-db/tail-containers-state-%s.db", t.Name)
		tenantValues["Tag"] = fmt.Sprintf("kubernetes.%s.*", hashFromTenantName(t.Name))
		input.Inputs = append(input.Inputs, fluentbitInputConfigWithTenant{
			Tenant:          t.Name,
			Values:          tenantValues,
			ParserN:         input.Input.ParserN,
			MultilineParser: input.Input.MultilineParser,
		})
	}
	// the regex will work only if we cut the prefix off. fluentbit doesn't care about the content, just the length
	input.KubernetesFilter["Kube_Tag_Prefix"] = `kubernetes.0000000000.var.log.containers.`
	return nil
}

func hashFromTenantName(input string) string {
	hasher := sha256.New()
	hasher.Write([]byte(input))
	hashBytes := hasher.Sum(nil)

	// Convert the hash to a hex string
	hashString := hex.EncodeToString(hashBytes)

	return hashString[0:10]
}
