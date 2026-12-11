// Copyright © 2025 Kube logging authors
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
	"slices"
	"strings"
	"testing"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/logging-operator/pkg/resources/model"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/types"
)

func TestInvalidFilterGrepConfig(t *testing.T) {
	invalidFilterGrep := &v1beta1.FilterGrep{
		Match:     "*",
		Regex:     []string{"regex", "reg2"},
		Exclude:   []string{"exclude"},
		LogicalOp: "AND",
	}

	_, err := toFluentdFilterGrep(invalidFilterGrep)

	assert.EqualError(t, err, "failed to parse grep filter for fluentbit, LogicalOp is set, it's not possible to set both Regex and Exclude")
}

func TestValidFilterGrepConfig(t *testing.T) {
	filterGrep := &v1beta1.FilterGrep{
		Match:     "*",
		Regex:     []string{"regex1", "regex2"},
		LogicalOp: "AND",
	}

	expectedFluentFilterGrep := &FluentdFilterGrep{
		Match:     "*",
		Regex:     []string{"regex1", "regex2"},
		LogicalOp: "AND",
	}

	parserFluentdFilterGrep, err := toFluentdFilterGrep(filterGrep)

	assert.NoError(t, err)
	assert.EqualValues(t, parserFluentdFilterGrep, expectedFluentFilterGrep)
}

func TestBufferStorageServiceSection(t *testing.T) {
	testCases := []struct {
		name          string
		bufferStorage v1beta1.BufferStorage
		expected      []string
		notExpected   []string
	}{
		{
			name: "flush_on_shutdown enabled",
			bufferStorage: v1beta1.BufferStorage{
				StoragePath:                   "/buffers",
				StorageBacklogFlushOnShutdown: "On",
			},
			expected: []string{
				"storage.path  /buffers",
				"storage.backlog.flush_on_shutdown  On",
			},
		},
		{
			name: "flush_on_shutdown disabled explicitly",
			bufferStorage: v1beta1.BufferStorage{
				StorageBacklogFlushOnShutdown: "Off",
			},
			expected: []string{"storage.backlog.flush_on_shutdown  Off"},
		},
		{
			name:          "flush_on_shutdown unset stays out of the config",
			bufferStorage: v1beta1.BufferStorage{StoragePath: "/buffers"},
			expected:      []string{"storage.path  /buffers"},
			notExpected:   []string{"storage.backlog.flush_on_shutdown"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			mapped, err := types.NewStructToStringMapper(nil).StringsMap(testCase.bufferStorage)
			require.NoError(t, err)

			rendered, err := generateConfig(fluentBitConfig{BufferStorage: mapped})
			require.NoError(t, err)

			for _, expected := range testCase.expected {
				assert.Contains(t, rendered, expected)
			}
			for _, notExpected := range testCase.notExpected {
				assert.NotContains(t, rendered, notExpected)
			}
		})
	}
}

func TestForwardOutputTLS(t *testing.T) {
	testCases := []struct {
		name        string
		host        string
		tls         fluentForwardOutputTLSConfig
		expected    []string
		notExpected []string
	}{
		{
			name:        "tls disabled renders no tls settings",
			tls:         fluentForwardOutputTLSConfig{},
			notExpected: []string{"tls ", "tls.verify", "tls.vhost", "Shared_Key"},
		},
		{
			name: "server verification is off by default",
			tls:  fluentForwardOutputTLSConfig{Enabled: true},
			expected: []string{
				"tls           On",
				"tls.verify    Off",
				"tls.ca_file   /fluent-bit/tls/ca.crt",
				"tls.crt_file  /fluent-bit/tls/tls.crt",
				"tls.key_file  /fluent-bit/tls/tls.key",
				"Empty_Shared_Key true",
			},
			notExpected: []string{"tls.vhost"},
		},
		{
			name: "mutual tls verifies the server certificate",
			tls:  fluentForwardOutputTLSConfig{Enabled: true, Verify: true, SharedKey: "s3cr3t"},
			expected: []string{
				"tls.verify    On",
				"tls.crt_file  /fluent-bit/tls/tls.crt",
				"Shared_Key    s3cr3t",
			},
			notExpected: []string{"tls.vhost", "Empty_Shared_Key"},
		},
		{
			name: "vhost is sent as SNI",
			tls:  fluentForwardOutputTLSConfig{Enabled: true, Verify: true, VHost: "fluentd.example.com"},
			expected: []string{
				"tls.verify    On",
				"tls.vhost     fluentd.example.com",
			},
			notExpected: []string{"tls.verify_hostname"},
		},
		{
			// Fluent Bit checks the target host, minus any trailing dot, when tls.vhost is unset.
			name: "hostname verification without vhost leaves the name to fluent bit",
			host: "mtls-fluentd.logging.svc.cluster.local.",
			tls:  fluentForwardOutputTLSConfig{Enabled: true, Verify: true, VerifyHostname: true},
			expected: []string{
				"tls.verify    On",
				"tls.verify_hostname On",
			},
			notExpected: []string{"tls.vhost"},
		},
		{
			name: "hostname verification checks an explicit vhost",
			host: "mtls-fluentd.logging.svc.cluster.local.",
			tls:  fluentForwardOutputTLSConfig{Enabled: true, Verify: true, VerifyHostname: true, VHost: "fluentd.example.com"},
			expected: []string{
				"tls.verify_hostname On",
				"tls.vhost     fluentd.example.com",
			},
			notExpected: []string{"tls.vhost     mtls-fluentd"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			host := testCase.host
			if host == "" {
				host = "fluentd.logging.svc"
			}
			rendered, err := generateConfig(fluentBitConfig{
				FluentForwardOutput: &fluentForwardOutputConfig{
					Targets: []forwardTargetConfig{{Match: "*", Host: host, Port: 24240}},
					TLS:     testCase.tls,
				},
			})
			require.NoError(t, err)

			for _, expected := range testCase.expected {
				assert.Contains(t, rendered, expected)
			}
			for _, notExpected := range testCase.notExpected {
				assert.NotContains(t, rendered, notExpected)
			}
		})
	}
}

func TestValidateForwardTLS(t *testing.T) {
	testCases := []struct {
		name    string
		tls     v1beta1.FluentbitTLS
		wantErr bool
	}{
		{name: "nothing set", tls: v1beta1.FluentbitTLS{}},
		{name: "verify only", tls: v1beta1.FluentbitTLS{Verify: new(true)}},
		{name: "verify and hostname", tls: v1beta1.FluentbitTLS{Verify: new(true), VerifyHostname: new(true)}},
		{name: "hostname without verify", tls: v1beta1.FluentbitTLS{VerifyHostname: new(true)}, wantErr: true},
		{name: "hostname with verify off", tls: v1beta1.FluentbitTLS{Verify: new(false), VerifyHostname: new(true)}, wantErr: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateForwardTLS(&testCase.tls)
			if testCase.wantErr {
				assert.ErrorContains(t, err, "tls.verifyHostname requires tls.verify")
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// fluent-bit splits a modify rule on spaces, and from 5.2 it refuses to start on a rule with more than two arguments.
func TestModifyArgumentsStayOneToken(t *testing.T) {
	set := func(key, value string) v1beta1.FilterModify {
		return v1beta1.FilterModify{Rules: []v1beta1.FilterModifyRule{{Set: &v1beta1.FilterKeyValue{Key: key, Value: value}}}}
	}
	testCases := map[string]struct {
		modify   v1beta1.FilterModify
		expected string
	}{
		"an argument without a space is rendered as written": {
			modify:   set("note", "hello"),
			expected: `Set note hello`,
		},
		"a space at the start or the end alone is rendered as written": {
			modify: v1beta1.FilterModify{Rules: []v1beta1.FilterModifyRule{
				{Rename: &v1beta1.FilterKeyValue{Key: " level", Value: "lvl "}},
			}},
			expected: `Rename  level lvl `,
		},
		"a value with a space is quoted": {
			modify:   set("note", "hello world"),
			expected: `Set note "hello world"`,
		},
		"a key with a space is quoted": {
			modify: v1beta1.FilterModify{Rules: []v1beta1.FilterModifyRule{
				{Rename: &v1beta1.FilterKeyValue{Key: "old name", Value: "new"}},
			}},
			expected: `Rename "old name" new`,
		},
		"a quote or a backslash inside a quoted argument is escaped": {
			modify:   set("note", `say "hi" \o/`),
			expected: `Set note "say \"hi\" \\o/"`,
		},
		"an argument that the user quoted with double quotes is left as it is": {
			modify:   set("note", `"hello world"`),
			expected: `Set note "hello world"`,
		},
		"an argument that the user quoted with single quotes is left as it is": {
			modify:   set("note", `'hello world'`),
			expected: `Set note 'hello world'`,
		},
		"an argument that starts with a quote but is more than one token is quoted": {
			modify:   set("note", `"hi" there`),
			expected: `Set note "\"hi\" there"`,
		},
		"an argument with an opening quote and no closing quote is quoted": {
			modify:   set("note", `'tis`),
			expected: `Set note "'tis"`,
		},
		"an escaped quote at the end does not close the argument": {
			modify:   set("note", `"a\"`),
			expected: `Set note "\"a\\\""`,
		},
		"a condition value with a space is quoted": {
			modify: v1beta1.FilterModify{Conditions: []v1beta1.FilterModifyCondition{
				{KeyValueEquals: &v1beta1.FilterKeyValue{Key: "level", Value: "not found"}},
			}},
			expected: `Condition Key_value_equals level "not found"`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			rendered, err := generateConfig(fluentBitConfig{FilterModify: []v1beta1.FilterModify{testCase.modify}})
			require.NoError(t, err)

			assert.Contains(t, rendered, "    "+testCase.expected+"\n")
		})
	}
}

// The CRD field is DB_Sync, which fluent-bit ignores. Renaming the field would drop the setting for
// anyone already using it, so the rendered key is corrected instead.
func TestInputTailRendersTheDBSyncKeyFluentBitUnderstands(t *testing.T) {
	mapped, err := types.NewStructToStringMapper(nil).StringsMap(v1beta1.InputTail{DBSync: "Normal"})
	require.NoError(t, err)
	require.Contains(t, mapped, "DB_Sync")

	rendered, err := generateConfig(fluentBitConfig{Input: fluentbitInputConfig{Values: renameInputKeys(mapped)}})
	require.NoError(t, err)

	assert.Contains(t, rendered, "DB.sync  Normal")
	assert.NotContains(t, rendered, "DB_Sync")
}

func TestNetworkDNSPreferIPFamily(t *testing.T) {
	testCases := []struct {
		name        string
		network     v1beta1.FluentbitNetwork
		expected    []string
		notExpected []string
	}{
		{
			name:        "prefer IPv6",
			network:     v1beta1.FluentbitNetwork{DNSPreferIPV6: new(true)},
			expected:    []string{"net.dns.prefer_ipv6 true"},
			notExpected: []string{"net.dns.prefer_ipv4"},
		},
		{
			name:        "prefer IPv4",
			network:     v1beta1.FluentbitNetwork{DNSPreferIPV4: new(true)},
			expected:    []string{"net.dns.prefer_ipv4 true"},
			notExpected: []string{"net.dns.prefer_ipv6"},
		},
		{
			name:        "unset stays out of the config",
			network:     v1beta1.FluentbitNetwork{},
			notExpected: []string{"net.dns.prefer_ipv4", "net.dns.prefer_ipv6"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			rendered, err := generateConfig(fluentBitConfig{
				FluentForwardOutput: &fluentForwardOutputConfig{
					Targets: []forwardTargetConfig{{
						Match: "*",
						Host:  "fluentd.logging.svc.cluster.local",
						Port:  24240,
					}},
					Network: newFluentbitNetwork(testCase.network),
				},
			})
			require.NoError(t, err)

			for _, expected := range testCase.expected {
				assert.Contains(t, rendered, expected)
			}
			for _, notExpected := range testCase.notExpected {
				assert.NotContains(t, rendered, notExpected)
			}
		})
	}
}

type fixedReplicas int32

func (r fixedReplicas) GetReplicaCount(context.Context) (*int32, error) {
	return new(int32(r)), nil
}

func renderedConfigs(t *testing.T, spec v1beta1.FluentbitSpec) map[string][]byte {
	t.Helper()

	return renderedConfigsFor(t, spec, &v1beta1.Logging{
		Name: "test",
		Spec: v1beta1.LoggingSpec{ControlNamespace: "logging", FluentdSpec: &v1beta1.FluentdSpec{}},
	})
}

func renderedConfigsFor(t *testing.T, spec v1beta1.FluentbitSpec, source *v1beta1.Logging, cluster ...client.Object) map[string][]byte {
	t.Helper()

	object, err := configSecretFor(t, spec, source, cluster...)
	require.NoError(t, err)
	secret, ok := object.(*corev1.Secret)
	require.True(t, ok)
	return secret.Data
}

func configSecretFor(t *testing.T, spec v1beta1.FluentbitSpec, source *v1beta1.Logging, cluster ...client.Object) (runtime.Object, error) {
	t.Helper()

	require.NoError(t, v1beta1.FluentBitDefaults(&spec))
	scheme := runtime.NewScheme()
	require.NoError(t, clientgoscheme.AddToScheme(scheme))
	require.NoError(t, v1beta1.AddToScheme(scheme))
	k8s := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cluster...).Build()
	r := &Reconciler{
		Logging:              source,
		logger:               logr.Discard(),
		fluentbitSpec:        &spec,
		nameProvider:         NewLegacyFluentbitNameProvider(source),
		loggingDataProvider:  fixedReplicas(2),
		loggingResourcesRepo: model.NewLoggingResourceRepository(k8s, logr.Discard()),
		resourceReconciler:   reconciler.NewGenericReconciler(k8s, logr.Discard(), reconciler.ReconcilerOpts{}),
	}

	object, _, err := r.configSecret()
	return object, err
}

// TestValidateForwardTLS covers the rule itself; this checks that rendering the config enforces it.
func TestConfigSecretRejectsVerifyHostnameWithoutVerify(t *testing.T) {
	_, err := configSecretFor(t,
		v1beta1.FluentbitSpec{TLS: &v1beta1.FluentbitTLS{Enabled: new(true), VerifyHostname: new(true)}},
		&v1beta1.Logging{
			Name: "test",
			Spec: v1beta1.LoggingSpec{ControlNamespace: "logging", FluentdSpec: &v1beta1.FluentdSpec{}},
		})
	assert.ErrorContains(t, err, "tls.verifyHostname requires tls.verify")
}

func TestForwardSettingsAreRenderedWhereFluentBitReadsThem(t *testing.T) {
	tlsSettings := []string{
		"tls           On",
		"tls.verify    Off",
		"tls.ca_file   /fluent-bit/tls/ca.crt",
		"tls.crt_file  /fluent-bit/tls/tls.crt",
		"tls.key_file  /fluent-bit/tls/tls.key",
	}
	forwardOptions := func() *v1beta1.ForwardOptions {
		return &v1beta1.ForwardOptions{
			TimeAsInteger:         true,
			SendOptions:           true,
			RequireAckResponse:    true,
			Tag:                   "custom",
			Workers:               new(4),
			StorageTotalLimitSize: "1G",
		}
	}
	readPerNode := []string{
		"Time_as_Integer  true",
		"Send_options  true",
		"Require_ack_response  true",
		"Tag  custom",
		"Retain_Metadata_In_Forward_Mode  false",
	}
	readPerOutput := []string{
		"Retry_Limit  False",
		"Workers  4",
		"storage.total_limit_size  1G",
	}
	testCases := []struct {
		name         string
		spec         v1beta1.FluentbitSpec
		onOutput     []string
		notOnOutput  []string
		onEveryNode  []string
		notOnAnyNode []string
	}{
		{
			name:     "a direct connection sets TLS on the output",
			spec:     v1beta1.FluentbitSpec{TLS: &v1beta1.FluentbitTLS{Enabled: new(true), SharedKey: "s3cr3t"}},
			onOutput: slices.Concat(tlsSettings, []string{"Shared_Key    s3cr3t"}),
		},
		{
			name: "an upstream sets TLS on every node, not on the output",
			spec: v1beta1.FluentbitSpec{
				EnableUpstream: true,
				TLS:            &v1beta1.FluentbitTLS{Enabled: new(true), SharedKey: "s3cr3t"},
			},
			notOnOutput: []string{"tls", "Shared_Key"},
			onEveryNode: slices.Concat(tlsSettings, []string{"Shared_Key    s3cr3t"}),
		},
		{
			name: "an upstream node without a shared key sends an empty one",
			spec: v1beta1.FluentbitSpec{
				EnableUpstream: true,
				TLS:            &v1beta1.FluentbitTLS{Enabled: new(true)},
			},
			onEveryNode: slices.Concat(tlsSettings, []string{"Empty_Shared_Key true"}),
		},
		{
			name: "an upstream verifies the server certificate of every node",
			spec: v1beta1.FluentbitSpec{
				EnableUpstream: true,
				TLS: &v1beta1.FluentbitTLS{
					Enabled:        new(true),
					Verify:         new(true),
					VerifyHostname: new(true),
					VHost:          "fluentd.example.com",
				},
			},
			notOnOutput: []string{"tls"},
			onEveryNode: []string{"tls.verify    On", "tls.verify_hostname On", "tls.vhost     fluentd.example.com"},
		},
		{
			name:         "an upstream without TLS has plain nodes",
			spec:         v1beta1.FluentbitSpec{EnableUpstream: true},
			notOnOutput:  []string{"tls", "Shared_Key"},
			notOnAnyNode: []string{"tls", "Shared_Key"},
		},
		{
			name:     "a direct connection sets every forward option on the output",
			spec:     v1beta1.FluentbitSpec{ForwardOptions: forwardOptions()},
			onOutput: slices.Concat(readPerNode, readPerOutput),
		},
		{
			name:         "an upstream sets on every node the forward options that fluent-bit reads per node",
			spec:         v1beta1.FluentbitSpec{EnableUpstream: true, ForwardOptions: forwardOptions()},
			onOutput:     readPerOutput,
			notOnOutput:  readPerNode,
			onEveryNode:  readPerNode,
			notOnAnyNode: readPerOutput,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			configs := renderedConfigs(t, testCase.spec)

			_, output, found := strings.Cut(string(configs[BaseConfigName]), "[OUTPUT]")
			require.True(t, found)
			for _, expected := range testCase.onOutput {
				assert.Contains(t, output, expected)
			}
			for _, notExpected := range testCase.notOnOutput {
				assert.NotContains(t, output, notExpected)
			}

			if !testCase.spec.EnableUpstream {
				return
			}
			nodes := strings.Split(string(configs[UpstreamConfigName]), "[NODE]")[1:]
			require.Len(t, nodes, 2)
			for _, node := range nodes {
				for _, expected := range testCase.onEveryNode {
					assert.Contains(t, node, expected)
				}
				for _, notExpected := range testCase.notOnAnyNode {
					assert.NotContains(t, node, notExpected)
				}
			}
		})
	}
}

func outputFor(t *testing.T, configs map[string][]byte, tenant string) string {
	t.Helper()

	match := "kubernetes." + hashFromTenantName(tenant) + ".*"
	for _, output := range strings.Split(string(configs[BaseConfigName]), "[OUTPUT]")[1:] {
		if strings.Contains(output, match) {
			return output
		}
	}
	require.Failf(t, "missing output", "no output matches tenant %s", tenant)
	return ""
}

func TestTenantOutputs(t *testing.T) {
	logging := func(name string, fluentd *v1beta1.FluentdSpec) *v1beta1.Logging {
		return &v1beta1.Logging{
			Name: name,
			Spec: v1beta1.LoggingSpec{LoggingRef: name + "-ref", ControlNamespace: name, FluentdSpec: fluentd},
		}
	}
	tls := &v1beta1.FluentbitTLS{Enabled: new(true), SharedKey: "s3cr3t"}
	tlsSettings := []string{"tls           On", "Shared_Key    s3cr3t"}
	testCases := []struct {
		name        string
		source      *v1beta1.Logging
		spec        v1beta1.FluentbitSpec
		tenants     []string
		tenant      string
		onOutput    []string
		notOnOutput []string
	}{
		{
			name:        "the source reaches its own aggregator through its upstream",
			source:      logging("ops", &v1beta1.FluentdSpec{}),
			spec:        v1beta1.FluentbitSpec{EnableUpstream: true, TLS: tls},
			tenants:     []string{"ops", "team-a"},
			tenant:      "ops",
			onOutput:    []string{"Upstream      /fluent-bit/etc-operator/upstream.conf"},
			notOnOutput: []string{"Host", "tls"},
		},
		{
			name:        "without an upstream the source reaches its own aggregator at its service",
			source:      logging("ops", &v1beta1.FluentdSpec{}),
			spec:        v1beta1.FluentbitSpec{TLS: tls},
			tenants:     []string{"ops", "team-a"},
			tenant:      "ops",
			onOutput:    slices.Concat(tlsSettings, []string{"Host          ops-fluentd.ops.svc"}),
			notOnOutput: []string{"Upstream"},
		},
		{
			name:   "a tenant is reached at its own aggregator, not through the upstream of the source",
			source: logging("ops", &v1beta1.FluentdSpec{}),
			spec: v1beta1.FluentbitSpec{
				EnableUpstream: true,
				TLS:            tls,
				ForwardOptions: &v1beta1.ForwardOptions{RequireAckResponse: true},
			},
			tenants: []string{"ops", "team-a"},
			tenant:  "team-a",
			onOutput: slices.Concat(tlsSettings, []string{
				"Host          team-a-fluentd.team-a.svc",
				"Require_ack_response  true",
			}),
			notOnOutput: []string{"Upstream"},
		},
		{
			name:    "a source without an aggregator sends to a tenant with its TLS and forward options",
			source:  logging("ops", nil),
			spec:    v1beta1.FluentbitSpec{TLS: tls},
			tenants: []string{"team-a"},
			tenant:  "team-a",
			onOutput: slices.Concat(tlsSettings, []string{
				"Retry_Limit  False",
				"Retain_Metadata_In_Forward_Mode  false",
			}),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			route := &v1beta1.LoggingRoute{Name: "tenants", Spec: v1beta1.LoggingRouteSpec{Source: testCase.source.Spec.LoggingRef}}
			for _, tenant := range testCase.tenants {
				route.Status.Tenants = append(route.Status.Tenants, v1beta1.Tenant{Name: tenant})
			}

			configs := renderedConfigsFor(t, testCase.spec, testCase.source,
				testCase.source, logging("team-a", &v1beta1.FluentdSpec{}), route)

			output := outputFor(t, configs, testCase.tenant)
			for _, expected := range testCase.onOutput {
				assert.Contains(t, output, expected)
			}
			for _, notExpected := range testCase.notOnOutput {
				assert.NotContains(t, output, notExpected)
			}
		})
	}
}
