// Copyright © 2019 Banzai Cloud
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

const (
	BaseConfigName          = "fluent-bit.conf"
	UpstreamConfigName      = "upstream.conf"
	CustomParsersConfigName = "custom-parsers.conf"
	CRIParserConfigName     = "cri-log-parser.conf"
	StockConfigPath         = "/fluent-bit/etc"
	StockBinPath            = "/fluent-bit/bin/fluent-bit"
	OperatorConfigPath      = "/fluent-bit/etc-operator"
)

var fluentBitConfigTemplate = `
[SERVICE]
    Flush        {{ .Flush }}
    Grace        {{ .Grace }}
    {{- if .ForceHotReloadAfterGrace }}
    Hot_Reload.Ensure_Thread_Safety off
    {{- end }}
    Daemon       Off
    Log_Level    {{ .LogLevel }}
    Parsers_File {{ .DefaultParsers }}
    {{- if .CustomParsers }}
    Parsers_File {{ .CustomParsers }}
    {{- end }}
    {{- if .CRIParser }}
    Parsers_File {{ .CRIParser }}
    {{- end }}
    Coro_Stack_Size    {{ .CoroStackSize }}
    {{- if .Monitor.Enabled }}
    HTTP_Server  On
    HTTP_Listen  {{ .Monitor.Bind }}
    HTTP_Port    {{ .Monitor.Port }}
    {{- end }}
    {{- range $key, $value := .BufferStorage }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
    {{- if .HealthCheck }}
    Health_Check On
    {{- if.HealthCheck.HCErrorsCount }}
    HC_Errors_Count {{ .HealthCheck.HCErrorsCount }}
    {{- end }}
    {{- if.HealthCheck.HCRetryFailureCount }}
    HC_Retry_Failure_Count {{ .HealthCheck.HCRetryFailureCount }}
    {{- end }}
    {{- if.HealthCheck.HCPeriod }}
    HC_Period {{ .HealthCheck.HCPeriod }}
    {{- end }}
    {{- end }}

{{- if .Inputs }}
{{- range $input := .Inputs }}
# Tenant: {{ $input.Tenant }}
{{- template "input" $input }}
{{- end }}
{{- else }}
{{- template "input" .Input }}
{{- end }}

{{- if .FluentdFilterGrep }}
[FILTER]
    Name        grep
    Match       {{ .FluentdFilterGrep.Match }}

    {{- if .FluentdFilterGrep.LogicalOp }}
    Logical_Op  {{ .FluentdFilterGrep.LogicalOp }}
    {{- end }}

    {{- range $value := .FluentdFilterGrep.Regex }}
    Regex       {{ $value }}
    {{- end }}

    {{- range $value := .FluentdFilterGrep.Exclude }}
    Exclude     {{ $value }}
    {{- end }}
{{- end}}

{{- if not .DisableKubernetesFilter }}
[FILTER]
    Name        kubernetes
    {{- range $key, $value := .KubernetesFilter }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
{{- end}}

{{- if .AwsFilter }}
[FILTER]
    Name        aws
    {{- range $key, $value := .AwsFilter }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
{{- end}}

{{- range $modify := .FilterModify }}

[FILTER]
    Name modify
    Match *
    {{- range $condition := $modify.Conditions }}
    {{- $operation :=  $condition.Operation }}
    Condition {{ $operation.Op }} {{ modifyArgument $operation.Key }} {{ if $operation.Value }}{{ modifyArgument $operation.Value }}{{ end }}
    {{- end }}

    {{- range $rule := $modify.Rules }}
    {{- $operation :=  $rule.Operation }}
    {{ $operation.Op }} {{ modifyArgument $operation.Key }} {{ if $operation.Value }}{{ modifyArgument $operation.Value }}{{ end }}
    {{- end }}
{{- end}}

{{- with $out := .FluentForwardOutput }}
{{- range $target := $out.Targets }}
[OUTPUT]
    Name          forward
    Match         {{ $target.Match }}
    {{- if $target.Upstream }}
    Upstream      {{ $out.Upstream.Config.Path }}
    {{- else }}
    Host          {{ $target.Host }}
    Port          {{ $target.Port }}
    {{- template "forward-tls" $out.TLS }}
    {{- end }}
    {{- template "network" $out }}
    {{- range $key, $value := $out.OutputOptions $target }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
{{- end }}
{{- end }}

{{- with $out := .SyslogNGOutput }}
{{- range $target := $out.Targets }}
[OUTPUT]
    Name tcp
    Match {{ $target.Match }}
    Host {{ $target.Host }}
    Port {{ $target.Port }}
    Format json_lines
    {{- with $out.JSONDateKey }}
    json_date_key {{ . }}
    {{- end }}
    {{- with $out.JSONDateFormat }}
    json_date_format {{ . }}
    {{- end }}
    {{- with $out.Workers }}
    Workers {{ . }}
    {{- end }}
    {{- with $out.RetryLimit }}
    Retry_Limit {{ . }}
    {{- end }}
    {{- template "network" $out }}
{{- end }}
{{- end }}
`

// With an upstream file fluent-bit reads these keys from each [NODE] and ignores them on the [OUTPUT].
var fluentbitForwardTLSTemplate = `
    {{- define "forward-tls" }}
    {{- if .Enabled }}
    tls           On
    tls.verify    {{ if .Verify }}On{{ else }}Off{{ end }}
    {{- if .VerifyHostname }}
    tls.verify_hostname On
    {{- end }}
    {{- with .VHost }}
    tls.vhost     {{ . }}
    {{- end }}
    tls.ca_file   /fluent-bit/tls/ca.crt
    tls.crt_file  /fluent-bit/tls/tls.crt
    tls.key_file  /fluent-bit/tls/tls.key
    {{- if .SharedKey }}
    Shared_Key    {{ .SharedKey }}
    {{- else }}
    Empty_Shared_Key true
    {{- end }}
    {{- end }}
    {{- end }}
`

var fluentbitNetworkTemplate = `
    {{- define "network" }}
    {{- if .Network.ConnectTimeoutSet }}
    net.connect_timeout {{ .Network.ConnectTimeout }}
    {{- end }}
    {{- if .Network.ConnectTimeoutLogErrorSet }}
    net.connect_timeout_log_error {{ .Network.ConnectTimeoutLogError }}
    {{- end }}
    {{- if .Network.DNSMode }}
    net.dns.mode {{ .Network.DNSMode }}
    {{- end }}
    {{- if .Network.DNSPreferIPV4Set }}
    net.dns.prefer_ipv4 {{ .Network.DNSPreferIPV4 }}
    {{- end }}
    {{- if .Network.DNSPreferIPV6Set }}
    net.dns.prefer_ipv6 {{ .Network.DNSPreferIPV6 }}
    {{- end }}
    {{- if .Network.DNSResolver }}
    net.dns.resolver {{ .Network.DNSResolver }}
    {{- end }}
    {{- if .Network.KeepaliveSet}}
    net.keepalive {{if .Network.Keepalive }}on{{else}}off{{end}}
    {{- end }}
    {{- if .Network.KeepaliveIdleTimeoutSet }}
    net.keepalive_idle_timeout {{ .Network.KeepaliveIdleTimeout }}
    {{- end }}
    {{- if .Network.KeepaliveMaxRecycleSet }}
    net.keepalive_max_recycle {{ .Network.KeepaliveMaxRecycle }}
    {{- end }}
    {{- if .Network.SourceAddress }}
    net.source_address {{ .Network.SourceAddress }}
    {{- end }}
    {{- if .Network.MaxWorkerConnections }}
    net.max_worker_connections {{ .Network.MaxWorkerConnections }}
    {{- end }}
    {{- end }}
`

var fluentbitInputTemplate = `
{{- define "input" }}
[INPUT]
    Name         tail
    {{- range $key, $value := .Values }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
    {{- range $id, $v := .ParserN }}
    {{- if $v }}
    Parser_{{ $id}} {{$v}}
    {{- end }}
    {{- end }}
    {{- if .MultilineParser }}
    multiline.parser {{- range $i, $v := .MultilineParser }}{{ if $i }},{{ end}} {{ $v }}{{ end }}
    {{- end }}
{{- end }}
`

var upstreamConfigTemplate = `
[UPSTREAM]
    Name {{ .Upstream.Config.Name }}
{{- range $idx, $element:= .Upstream.Config.Nodes}}
[NODE]
    Name {{.Name}}
    Host {{.Host}}
    Port {{.Port}}
    {{- template "forward-tls" $.TLS }}
    {{- range $key, $value := $.NodeOptions }}
    {{- if $value }}
    {{ $key }}  {{$value}}
    {{- end }}
    {{- end }}
{{- end}}
`

var criParserConfig = `
[PARSER]
    Name cri-log-compatibility
    Format regex
    Regex ^(?<time>[^ ]+) (?<stream>stdout|stderr) (?<logtag>[^ ]*) (?<log>.*)$
    Time_Key    time
    Time_Format %Y-%m-%dT%H:%M:%S.%L%z
`
