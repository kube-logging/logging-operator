---
title: Exception Detector
weight: 200
generated_file: true
---

# Exception Detector
## Overview

This filter plugin consumes a log stream of JSON objects which contain single-line log messages. If a consecutive sequence of log messages form an exception stack trace, they forwarded as a single, combined JSON object. Otherwise, the input log data is forwarded as is. More info at https://github.com/GoogleCloudPlatform/fluent-plugin-detect-exceptions

> Note: As Tag management is not supported yet, this Plugin is **mutually exclusive** with [Tag normaliser](../tagnormaliser)

> Note: The plugin doesn't support [multiple Fluentd workers](https://docs.fluentd.org/deployment/multi-process-workers). If the Fluentd `workers` setting is greater than 1, flows using this filter are reported as invalid and reconciliation of the Logging resource stops until they are fixed, so neither the Fluentd nor the Fluent Bit resources are updated. To skip these flows and apply the rest of the configuration instead, enable `skipInvalidResources` on the Logging resource. This is recommended when flow authors don't own the Logging resource. Using the filter in `globalFilters` or `defaultFlow` always stops reconciliation, and the problem is reported in the status of the Logging resource.

## Example output configurations

```yaml
filters:
  - detectExceptions:
    languages: java, python
    multiline_flush_interval: 0.1
```


## Configuration
## DetectExceptions

### force_line_breaks (bool, optional) {#detectexceptions-force_line_breaks}

Force line breaks between each lines when comibining exception stacks.

Default: false

### languages ([]string, optional) {#detectexceptions-languages}

Programming languages for which to detect exceptions.

Default: `[]`

### match_tag (string, optional) {#detectexceptions-match_tag}

Tag used in match directive.

Default: `kubernetes.**`

### max_bytes (int, optional) {#detectexceptions-max_bytes}

Maximum number of bytes to flush (0 means no limit)

Default: 0

### max_lines (int, optional) {#detectexceptions-max_lines}

Maximum number of lines to flush (0 means no limit)

Default: 1000

### message (string, optional) {#detectexceptions-message}

The field which contains the raw message text in the input JSON data.

Default: ""

### multiline_flush_interval (string, optional) {#detectexceptions-multiline_flush_interval}

The interval of flushing the buffer for multiline format.

Default: nil

### remove_tag_prefix (string, optional) {#detectexceptions-remove_tag_prefix}

The prefix to be removed from the input tag when outputting a record.

Default: kubernetes

### stream (string, optional) {#detectexceptions-stream}

Separate log streams by this field in the input JSON data.

Default: ""




## Example `Exception Detector` filter configurations

{{< highlight yaml >}}
apiVersion: logging.banzaicloud.io/v1beta1
kind: Flow
metadata:
  name: demo-flow
spec:
  filters:
    - detectExceptions:
        multiline_flush_interval: 0.1
        languages:
          - java
          - python
  selectors: {}
  localOutputRefs:
    - demo-output
{{</ highlight >}}

Fluentd config result:

{{< highlight xml >}}
<match kubernetes.**>
  @type detect_exceptions
  @id test_detect_exceptions
  languages ["java","python"]
  multiline_flush_interval 0.1
  remove_tag_prefix kubernetes
</match>
{{</ highlight >}}


---
