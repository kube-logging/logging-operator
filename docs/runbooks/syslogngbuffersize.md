# SyslogNGBufferSize

The syslog-ng buffer volume is running out of space.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

Less than 10% (warning) or 5% (critical) of the volume mounted at `/buffers` is free, for 10 minutes. The value comes from the node exporter sidecar that the operator adds when `bufferVolumeMetrics` is enabled.

## Impact

When the volume is full, syslog-ng cannot buffer new data. Messages that do not fit into the disk buffer are dropped.

## Diagnosis

- Check the usage of the buffer volume:
  ```shell
  kubectl -n <control-namespace> exec <logging>-syslog-ng-0 -c syslog-ng -- df -h /buffers
  ```
- A full buffer is almost always caused by outputs that cannot keep up or are failing; check for retry, error and queue alerts and the container logs:
  ```shell
  kubectl -n <control-namespace> logs <logging>-syslog-ng-0 -c syslog-ng | grep -iE 'retry|error|warn'
  ```
- Check the size of the PersistentVolumeClaims:
  ```shell
  kubectl -n <control-namespace> get pvc | grep <logging>-syslog-ng
  ```

## Mitigation

- Fix the failing or slow destinations first; the buffer drains once data flows again.
- If the volume is too small for normal operation, increase the size of the buffer volume (`bufferStorageVolume`) in the syslog-ng spec (`spec.syslogNG` of the `Logging`, or the `SyslogNGConfig` resource).
- If you scaled the aggregator down, buffers left on the removed replicas can be drained with the [volume drainer](../volume-drainer.md).
