# FluentdQueueLength

The Fluentd output buffer queue is growing.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

The Fluentd buffer queue length (`fluentd_status_buffer_queue_length`) is growing: the warning fires when its 5 minute rate stays above 0.3, the critical one above 0.5, for 1 minute. Chunks are queued faster than the outputs flush them.

## Impact

Delivery of logs is delayed. If the queue keeps growing, the buffer fills up and, depending on the overflow settings, new records are either rejected (pushing back on Fluent Bit) or dropped.

## Diagnosis

- Find out which output is slow. Retry and error alerts firing at the same time point to a failing destination; the container logs name the output and the error:
  ```shell
  kubectl -n <control-namespace> logs <logging>-fluentd-0 -c fluentd | grep -iE 'retry|error|warn'
  ```
- Compare the incoming rate with the outgoing rate. A sudden increase of incoming records (see `FluentdRecordsCountsHigh`) can overload an otherwise healthy destination.
- Check the CPU and memory of the pods: a throttled aggregator flushes slowly.
  ```shell
  kubectl -n <control-namespace> top pod | grep <logging>-fluentd
  ```

## Mitigation

- If a destination is down or rejecting data, fix the destination or its credentials; the queue drains once it accepts data again.
- If the destination is healthy but slow, tune the output: increase `flush_thread_count` or the chunk size in the `buffer` section of the `Output`/`ClusterOutput`.
- If the aggregator itself is the bottleneck, scale it out with `scaling.replicas` in the Fluentd spec (`spec.fluentd` of the `Logging`, or the `FluentdConfig` resource), or give it more CPU.
