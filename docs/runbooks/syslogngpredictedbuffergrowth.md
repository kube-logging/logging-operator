# SyslogNGPredictedBufferGrowth

The syslog-ng buffer is predicted to keep growing.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

`predict_linear` over the last 10 minutes predicts that the syslog-ng memory queue usage (`syslogng_memory_queue_memory_usage_bytes`) will be higher in 10 minutes than it is now, for 10 minutes.

## Impact

The buffer fills up if the trend continues. This alert is an early warning before `SyslogNGQueueLength` and `SyslogNGBufferSize` fire.

## Diagnosis

- Check whether an output is failing or slow; retry and error alerts usually fire as well. The container logs name the output:
  ```shell
  kubectl -n <control-namespace> logs <logging>-syslog-ng-0 -c syslog-ng | grep -iE 'retry|error|warn'
  ```
- Check whether the incoming log volume increased.

## Mitigation

- Follow the mitigation of `SyslogNGQueueLength`: fix the failing destination, tune the output, or scale the aggregator.
