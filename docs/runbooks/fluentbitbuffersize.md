# FluentbitBufferSize

The Fluent Bit buffer volume is running out of space.

> Names in angle brackets are placeholders. `<fluentbit-namespace>` is the namespace of the Fluent Bit DaemonSet: the `controlNamespace` of the `Logging`, unless `fluentBitAgentNamespace` is set. `<fluentbit-pod>` is the pod in the `pod` label of the firing alert.

## Meaning

Less than 10% (warning) or 5% (critical) of the volume mounted at `/buffers` is free, for 10 minutes. The value comes from the node exporter sidecar that the operator adds when `bufferVolumeMetrics` is enabled.

## Impact

When the volume is full, Fluent Bit cannot buffer new data. Depending on its storage settings, Fluent Bit then pauses the inputs or discards the oldest chunks, and container logs that rotate away before they are read are lost.

## Diagnosis

- Check the usage of the buffer volume per pod in Prometheus:
  ```promql
  node_filesystem_avail_bytes{mountpoint="/buffers", namespace="<fluentbit-namespace>"} / node_filesystem_size_bytes{mountpoint="/buffers", namespace="<fluentbit-namespace>"}
  ```
- A full buffer is almost always caused by outputs that cannot keep up or are failing; check for retry, error and queue alerts and the container logs:
  ```shell
  kubectl -n <fluentbit-namespace> logs <fluentbit-pod> -c fluent-bit | grep -iE 'retry|error|warn'
  ```

## Mitigation

- Fix the failing or slow destinations first; the buffer drains once data flows again.
- If the volume is too small for normal operation, increase the size of the buffer volume (`bufferStorageVolume`) in the `FluentbitAgent` resource (or `spec.fluentbit` of the `Logging`).
