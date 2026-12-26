# FluentdRetry

Fluentd keeps retrying to send logs to an output.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

`fluentd_status_retry_count` increased in the last 10 minutes, and that has held for 20 minutes. At least one destination is failing to accept data and Fluentd keeps retrying it.

## Impact

Logs for the affected output are delayed while retrying, and the buffer grows. When the retries run out or the buffer fills, logs can be lost.

## Diagnosis

- Find the failing output and the error in the logs:
  ```shell
  kubectl -n <control-namespace> logs <logging>-fluentd-0 -c fluentd | grep -iE 'retry|error'
  ```
- Check the status of your outputs; problems with the generated configuration are reported there:
  ```shell
  kubectl get outputs,clusteroutputs -A
  ```
- Check that the destination is reachable from the pod (DNS, NetworkPolicies, TLS certificates) and that credentials in the referenced Secrets are valid.

## Mitigation

- Fix the destination or the connection to it. Typical causes are an unreachable endpoint, expired credentials or certificates, rate limiting or quota on the receiving side, and records the destination rejects (for example a mapping conflict in Elasticsearch).
- Once the destination works, the retries succeed and the buffer drains.
