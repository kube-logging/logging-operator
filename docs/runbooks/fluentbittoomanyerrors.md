# FluentbitTooManyErrors

Fluent Bit fails to deliver logs to the aggregator.

> Names in angle brackets are placeholders. `<fluentbit-namespace>` is the namespace of the Fluent Bit DaemonSet: the `controlNamespace` of the `Logging`, unless `fluentBitAgentNamespace` is set. `<fluentbit-pod>` is the pod in the `pod` label of the firing alert.

## Meaning

`fluentbit_output_retries_failed_total` increased in the last 10 minutes, for 10 minutes: Fluent Bit gave up on some chunks after running out of retries.

## Impact

Chunks whose retries failed are discarded, so logs from the affected nodes are lost.

## Diagnosis

- Look at the errors in the logs of the Fluent Bit pod named in the alert (the `pod` or `instance` label):
  ```shell
  kubectl -n <fluentbit-namespace> logs <fluentbit-pod> -c fluent-bit | grep -iE 'error|retry|warn'
  ```
- Check that the aggregator (Fluentd or syslog-ng) is running and accepts connections; `FluentdNodeDown`, `SyslogNGNodeDown` and buffer alerts point to problems there.
- If Fluent Bit sends to the aggregator over TLS, check that the certificates are valid.

## Mitigation

- Fix the aggregator or the connection to it: unhealthy aggregator pods, a full aggregator buffer or broken TLS are the most common causes.
- If the aggregator is overloaded, scale it out.
- To survive longer outages, give Fluent Bit a filesystem buffer and more retries (`bufferStorage` and `bufferStorageVolume`, and `Retry_Limit` under `forwardOptions` in the `FluentbitAgent`).
