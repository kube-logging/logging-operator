// Copyright © 2026 Kube logging authors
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

package model

import (
	"bytes"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/render"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/types"
)

func renderForwardInput(t *testing.T, tls v1beta1.FluentdTLS) string {
	t.Helper()

	logging := loggingFor()
	logging.Spec.FluentdSpec = &v1beta1.FluentdSpec{TLS: tls}

	scheme := runtime.NewScheme()
	require.NoError(t, v1beta1.AddToScheme(scheme))
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()

	system, err := CreateSystem(LoggingResources{Logging: logging}, stubSecretLoaderFactory{client: cl}, logr.Discard())
	require.NoError(t, err)

	var b bytes.Buffer
	renderer := render.FluentRender{Out: &b, Indent: 2}
	require.NoError(t, renderer.RenderDirectives([]types.Directive{system.Input}, 0))
	return b.String()
}

// Fluentd is the server side of the Fluent Bit -> Fluentd forward connection. With TLS enabled it
// must demand a client certificate signed by the CA from its own secret, which is what makes the
// connection mutual once Fluent Bit verifies the server certificate (fluentbit tls.verify).
func TestForwardInputRequiresClientCertificateWithTLS(t *testing.T) {
	rendered := renderForwardInput(t, v1beta1.FluentdTLS{Enabled: true, SecretName: "fluentd-tls", SharedKey: "s3cr3t"})

	assert.Contains(t, rendered, "<transport tls>")
	for _, line := range []string{
		"ca_path /fluentd/tls/ca.crt",
		"cert_path /fluentd/tls/tls.crt",
		"private_key_path /fluentd/tls/tls.key",
		"client_cert_auth true",
		"shared_key s3cr3t",
	} {
		assert.Contains(t, rendered, line)
	}
}

func TestForwardInputWithoutTLS(t *testing.T) {
	rendered := renderForwardInput(t, v1beta1.FluentdTLS{})

	assert.NotContains(t, rendered, "<transport")
	assert.NotContains(t, rendered, "client_cert_auth")
	assert.NotContains(t, rendered, "<security>")
}
