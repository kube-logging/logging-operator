# Runbooks for the built-in alerts

When `prometheusRules` is enabled under `metrics` or `bufferVolumeMetrics`, the Logging operator creates `PrometheusRule` resources with the alerts below. Every alert links its runbook in the `runbook_url` annotation, which Alertmanager templates and most on-call tools can show next to the alert.

To link your own runbooks instead, override the annotations of an alert with `prometheusRulesOverride`. The override replaces the whole `annotations` map, so set `summary` and `description` as well:

```yaml
spec:
  fluentd:
    metrics:
      prometheusRules: true
      prometheusRulesOverride:
        - alert: FluentdNodeDown
          annotations:
            summary: fluentd cannot be scraped
            description: Prometheus could not scrape "{{ $labels.job }}" for more than 10 minutes.
            runbook_url: https://runbooks.example.com/fluentd-node-down
```

| Component | Alert |
| --- | --- |
| Fluentd | [FluentdNodeDown](fluentdnodedown.md) |
| Fluentd | [FluentdQueueLength](fluentdqueuelength.md) |
| Fluentd | [FluentdRecordsCountsHigh](fluentdrecordscountshigh.md) |
| Fluentd | [FluentdRetry](fluentdretry.md) |
| Fluentd | [FluentdOutputError](fluentdoutputerror.md) |
| Fluentd | [FluentdPredictedBufferGrowth](fluentdpredictedbuffergrowth.md) |
| Fluentd | [FluentdBufferSize](fluentdbuffersize.md) |
| syslog-ng | [SyslogNGNodeDown](syslogngnodedown.md) |
| syslog-ng | [SyslogNGQueueLength](syslogngqueuelength.md) |
| syslog-ng | [SyslogNGRecordsCountsHigh](syslogngrecordscountshigh.md) |
| syslog-ng | [SyslogNGRetry](syslogngretry.md) |
| syslog-ng | [SyslogNGOutputError](syslogngoutputerror.md) |
| syslog-ng | [SyslogNGPredictedBufferGrowth](syslogngpredictedbuffergrowth.md) |
| syslog-ng | [SyslogNGBufferSize](syslogngbuffersize.md) |
| Fluent Bit | [FluentbitBufferSize](fluentbitbuffersize.md) |
| Fluent Bit | [FluentbitTooManyErrors](fluentbittoomanyerrors.md) |
