// Copyright © 2019 Banzai Cloud
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package filter

import (
	"github.com/cisco-open/operator-tools/pkg/secret"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/types"
)

// +name:"Exception Detector"
// +weight:"200"
type _hugoExceptionDetector any //nolint:deadcode,unused

// +docName:"Exception Detector"
/*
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
*/
type _docExceptionDetector any //nolint:deadcode,unused

// +name:"Exception Detector"
// +url:"https://github.com/GoogleCloudPlatform/fluent-plugin-detect-exceptions"
// +version:"0.0.14"
// +description:"Exception Detector"
// +status:"GA"
type _metaDDetectExceptions any //nolint:deadcode,unused

// +kubebuilder:object:generate=true
type DetectExceptions struct {
	// The field which contains the raw message text in the input JSON data. (default: "")
	Message string `json:"message,omitempty"`
	// The prefix to be removed from the input tag when outputting a record. (default: kubernetes)
	RemoveTagPrefix string `json:"remove_tag_prefix,omitempty"`
	// The interval of flushing the buffer for multiline format. (default: nil)
	MultilineFlushInterval string `json:"multiline_flush_interval,omitempty"`
	// Programming languages for which to detect exceptions. (default: `[]`)
	Languages []string `json:"languages,omitempty"`
	// Maximum number of lines to flush (0 means no limit) (default: 1000)
	MaxLines int `json:"max_lines,omitempty"`
	// Maximum number of bytes to flush (0 means no limit) (default: 0)
	MaxBytes int `json:"max_bytes,omitempty"`
	// Separate log streams by this field in the input JSON data. (default: "")
	Stream string `json:"stream,omitempty"`
	// Force line breaks between each lines when comibining exception stacks. (default: false)
	ForceLineBreaks bool `json:"force_line_breaks,omitempty"`
	// Tag used in match directive. (default: `kubernetes.**`)
	MatchTag string `json:"match_tag,omitempty" plugin:"hidden"`
}

//
/*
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
*/
type _expDetectExceptions any //nolint:deadcode,unused

func (d *DetectExceptions) ToDirective(secretLoader secret.SecretLoader, id string) (types.Directive, error) {
	const pluginType = "detect_exceptions"
	detect := d.DeepCopy()
	if detect.RemoveTagPrefix == "" {
		detect.RemoveTagPrefix = "kubernetes"
	}
	if detect.MatchTag == "" {
		detect.MatchTag = "kubernetes.**"
	}
	detector := &types.OutputPlugin{
		Type:      pluginType,
		Directive: "match",
		Tag:       detect.MatchTag,
		Id:        id,
	}
	if params, err := types.NewStructToStringMapper(secretLoader).StringsMap(detect); err != nil {
		return nil, err
	} else {
		detector.Params = params
	}
	return detector, nil
}
