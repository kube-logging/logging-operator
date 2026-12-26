# FluentdPredictedBufferGrowth

The Fluentd buffer is predicted to keep growing.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

`predict_linear` over the last 10 minutes predicts that `fluentd_output_status_buffer_total_bytes` will be more than 50% larger in 10 minutes, while the buffers already hold more than 10 MiB, for 10 minutes.

## Impact

The buffer fills up if the trend continues. This alert is an early warning before `FluentdQueueLength` and `FluentdBufferSize` fire.

## Diagnosis

- Check whether an output is failing or slow; retry and error alerts usually fire as well. The container logs name the output:
  ```shell
  kubectl -n <control-namespace> logs <logging>-fluentd-0 -c fluentd | grep -iE 'retry|error|warn'
  ```
- Check whether the incoming log volume increased.

## Mitigation

- Follow the mitigation of `FluentdQueueLength`: fix the failing destination, tune the output, or scale the aggregator.
