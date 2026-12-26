# FluentdBufferSize

The Fluentd buffer volume is running out of space.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

Less than 10% (warning) or 5% (critical) of the volume mounted at `/buffers` is free, for 10 minutes. The value comes from the node exporter sidecar that the operator adds when `bufferVolumeMetrics` is enabled.

## Impact

When the volume is full, Fluentd cannot buffer new data. Depending on the `overflow_action` of the output buffers, Fluentd then rejects new records, which pushes back on Fluent Bit, or drops them.

## Diagnosis

- Check the usage of the buffer volume:
  ```shell
  kubectl -n <control-namespace> exec <logging>-fluentd-0 -c fluentd -- df -h /buffers
  ```
- A full buffer is almost always caused by outputs that cannot keep up or are failing; check for retry, error and queue alerts and the container logs:
  ```shell
  kubectl -n <control-namespace> logs <logging>-fluentd-0 -c fluentd | grep -iE 'retry|error|warn'
  ```
- Check the size of the PersistentVolumeClaims:
  ```shell
  kubectl -n <control-namespace> get pvc | grep <logging>-fluentd
  ```

## Mitigation

- Fix the failing or slow destinations first; the buffer drains once data flows again.
- If the volume is too small for normal operation, increase the size of the buffer volume (`bufferStorageVolume`) in the Fluentd spec (`spec.fluentd` of the `Logging`, or the `FluentdConfig` resource).
- If you scaled the aggregator down, buffers left on the removed replicas can be drained with the [volume drainer](../volume-drainer.md).
