# SyslogNGQueueLength

The syslog-ng output buffer queue is growing.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

A syslog-ng memory queue is filling up: `syslogng_memory_queue_events / syslogng_memory_queue_capacity` is above 30% (warning) or 50% (critical) for 1 minute. Messages arrive faster than a destination accepts them.

## Impact

Delivery of logs is delayed. If the queue keeps growing, the buffer fills up and, depending on the overflow settings, new records are either rejected (pushing back on Fluent Bit) or dropped.

## Diagnosis

- Find out which output is slow. Retry and error alerts firing at the same time point to a failing destination; the container logs name the output and the error:
  ```shell
  kubectl -n <control-namespace> logs <logging>-syslog-ng-0 -c syslog-ng | grep -iE 'retry|error|warn'
  ```
- Compare the incoming rate with the outgoing rate. A sudden increase of incoming records (see `SyslogNGRecordsCountsHigh`) can overload an otherwise healthy destination.
- Check the CPU and memory of the pods: a throttled aggregator flushes slowly.
  ```shell
  kubectl -n <control-namespace> top pod | grep <logging>-syslog-ng
  ```

## Mitigation

- If a destination is down or rejecting data, fix the destination or its credentials; the queue drains once it accepts data again.
- If the destination is healthy but slow, tune the output: tune the destination options of the `SyslogNGOutput`/`SyslogNGClusterOutput`, for example `workers` and `batch-lines` of the `http` output.
- If the aggregator itself is the bottleneck, scale it out with `scaling.replicas` in the syslog-ng spec (`spec.syslogNG` of the `Logging`, or the `SyslogNGConfig` resource), or give it more CPU.
