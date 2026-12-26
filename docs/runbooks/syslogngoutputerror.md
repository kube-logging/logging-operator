# SyslogNGOutputError

syslog-ng outputs reported errors.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

syslog-ng dropped messages in the last 10 minutes (`syslogng_output_events_total{result="dropped"}` increased).

## Impact

Dropped messages are lost.

## Diagnosis

- Find the output and the error message:
  ```shell
  kubectl -n <control-namespace> logs <logging>-syslog-ng-0 -c syslog-ng | grep -iE 'error|drop'
  ```
- Query which output reports the errors:
  ```promql
  increase(syslogng_output_events_total{result="dropped"}[10m]) > 0
  ```
- Check the status of the outputs and of the destination, as for `SyslogNGRetry`.

## Mitigation

- Fix the error at the destination or in the output configuration. If only some records fail (for example because of their format), fix them with a filter in the `Flow`, or route them to a separate output.
- To avoid drops while a destination is down, configure a disk buffer for the output.
