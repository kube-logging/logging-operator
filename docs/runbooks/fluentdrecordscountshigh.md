# FluentdRecordsCountsHigh

The number of records Fluentd emits rose sharply.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

The 5 minute rate of `fluentd_output_status_emit_records` is more than three times its 15 minute rate, per pod, for 1 minute. Some source started to log much more than before.

## Impact

Log volume spikes increase load on the aggregator and the destinations, fill buffers and can increase costs at a log vendor. It can also be the first sign of an incident in a workload, such as an error loop.

## Diagnosis

- Find which flow or workload produces the extra records. Query the per-output rate in Prometheus, for example:
  ```promql
  topk(10, sum by (namespace, pod, plugin_id, type) (rate(fluentd_output_status_emit_records[5m])))
  ```
- On the Fluent Bit side, `fluentbit_input_records_total` shows which node's inputs are busier. Then look for workloads with a high log rate, for example noisy pods with `kubectl logs`.

## Mitigation

- If the increase is expected (new workloads, more traffic), make sure the aggregator and the destinations are sized for it, and consider tuning the alert threshold with `prometheusRulesOverride`.
- If a single workload logs excessively, fix it at the source, or limit it with a filter in its `Flow` (for example `throttle` for Fluentd), or exclude it from collection.
