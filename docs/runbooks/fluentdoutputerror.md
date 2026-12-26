# FluentdOutputError

Fluentd outputs reported errors.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

`fluentd_output_status_num_errors` increased in the last 10 minutes.

## Impact

Some writes to a destination failed. Fluentd retries them for a while, but logs are lost if the errors persist.

## Diagnosis

- Find the output and the error message:
  ```shell
  kubectl -n <control-namespace> logs <logging>-fluentd-0 -c fluentd | grep -iE 'error|drop'
  ```
- Query which output reports the errors:
  ```promql
  sum by (namespace, pod, plugin_id, type) (increase(fluentd_output_status_num_errors[10m]))
  ```
- Check the status of the outputs and of the destination, as for `FluentdRetry`.

## Mitigation

- Fix the error at the destination or in the output configuration. If only some records fail (for example because of their format), fix them with a filter in the `Flow`, or route them to a separate output.
