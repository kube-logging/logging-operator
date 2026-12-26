# SyslogNGNodeDown

Prometheus cannot scrape the syslog-ng metrics endpoint.

> Names in angle brackets are placeholders. `<logging>` is the name of your `Logging` resource and `<control-namespace>` is its `spec.controlNamespace`. The `namespace`, `pod` and `job` labels of the firing alert tell you which instance is affected.

## Meaning

The `up` series of the syslog-ng metrics target has been `0` for 10 minutes: Prometheus reaches the target but the scrape fails, or the pod behind it is not running.

## Impact

The other alerts of the `syslog-ng` rule group depend on these metrics, so while this fires they cannot fire. If the pods are down, logs are not forwarded, and they pile up in the Fluent Bit buffers until those fill.

## Diagnosis

- Check that the pods are running and ready:
  ```shell
  kubectl -n <control-namespace> get statefulset/<logging>-syslog-ng -o wide
  kubectl -n <control-namespace> get pods -o wide | grep <logging>-syslog-ng
  kubectl -n <control-namespace> describe pod <logging>-syslog-ng-0
  ```
- Look for crash loops, `OOMKilled` or failed configuration checks in the container logs:
  ```shell
  kubectl -n <control-namespace> logs <logging>-syslog-ng-0 -c syslog-ng --previous
  ```
- Check that the metrics Service has endpoints and that the ServiceMonitor still selects it:
  ```shell
  kubectl -n <control-namespace> get endpoints | grep <logging>-syslog-ng-metrics
  kubectl -n <control-namespace> get servicemonitor | grep <logging>-syslog-ng
  ```
- Check the target's last scrape error on the Prometheus *Targets* page.

## Mitigation

- If the pod is crash looping, fix the cause shown in its logs. A configuration error usually comes from a recently changed `Flow`, `ClusterFlow`, `Output` or `ClusterOutput`; check the status of those resources and of the `Logging` resource.
- If the pod is `OOMKilled`, raise the memory limit (`resources`) in the syslog-ng spec (`spec.syslogNG` of the `Logging`, or the `SyslogNGConfig` resource).
- If the pods run but the scrape fails, check NetworkPolicies between Prometheus and the `<control-namespace>` namespace, and the `metrics` settings (port, path) in the syslog-ng spec (`spec.syslogNG` of the `Logging`, or the `SyslogNGConfig` resource).
