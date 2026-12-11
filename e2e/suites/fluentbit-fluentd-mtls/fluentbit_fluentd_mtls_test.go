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

package fluentbit_fluentd_mtls

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/cisco-open/operator-tools/pkg/types"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/logging-operator/e2e/internal/harness"
	"github.com/kube-logging/logging-operator/e2e/internal/image"
	"github.com/kube-logging/logging-operator/e2e/internal/wait"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/model/output"
)

const (
	release      = "fluentbit-fluentd-mtls"
	ns           = "logging"
	loggingName  = "mtls"
	tag          = "tag_fluentbit_fluentd_mtls"
	fluentdTLS   = "fluentd-tls"
	fluentbitTLS = "fluentbit-tls"
	sharedKey    = "e2e-shared-key"

	// How long Fluent Bit gets to (fail to) deliver before the negative check.
	// It flushes every second and retries on its own, so a working pipeline
	// delivers well within this.
	rejectWindow = time.Minute
)

var producerLabels = map[string]string{"my-unique-label": "log-producer"}

type keyPair struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
	kpem []byte
}

func newCA(t *testing.T, cn string) keyPair {
	t.Helper()
	return issue(t, &x509.Certificate{
		Subject:               pkix.Name{CommonName: cn},
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}, nil)
}

// issue signs template with parent, or self-signs it when parent is nil.
func issue(t *testing.T, template *x509.Certificate, parent *keyPair) keyPair {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	require.NoError(t, err)
	template.SerialNumber = serial
	template.NotBefore = time.Now().Add(-time.Hour)
	template.NotAfter = time.Now().Add(24 * time.Hour)

	signerCert, signerKey := template, key
	if parent != nil {
		signerCert, signerKey = parent.cert, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, signerCert, &key.PublicKey, signerKey)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)

	return keyPair{
		cert: cert,
		key:  key,
		pem:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		kpem: pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
	}
}

func tlsSecret(name string, ca, leaf keyPair) *corev1.Secret {
	return &corev1.Secret{
		Name:      name,
		Namespace: ns,
		Type:      corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"ca.crt":  ca.pem,
			"tls.crt": leaf.pem,
			"tls.key": leaf.kpem,
		},
	}
}

// replaceTLS swaps the data of an existing TLS secret and deletes the pods mounting it: neither
// Fluent Bit nor Fluentd re-reads certificate files while running. It returns once the deleted
// pods are gone, so a following pod-running wait cannot be satisfied by the old pods.
func replaceTLS(env *harness.Env, name string, ca, leaf keyPair, podLabels client.MatchingLabels) {
	t := env.T
	t.Helper()

	live := &corev1.Secret{}
	require.NoError(t, env.Client.Get(env.Ctx, client.ObjectKey{Namespace: ns, Name: name}, live))
	live.Data = tlsSecret(name, ca, leaf).Data
	require.NoError(t, env.Client.Update(env.Ctx, live))

	var old corev1.PodList
	require.NoError(t, env.Client.List(env.Ctx, &old, client.InNamespace(ns), podLabels))
	require.NoError(t, env.Client.DeleteAllOf(env.Ctx, &corev1.Pod{}, client.InNamespace(ns), podLabels))
	env.WaitFor(podsGone(old.Items, podLabels))
}

// podsGone matches by UID rather than name: the Fluentd StatefulSet recreates its pod under the
// same name, so a by-name check could see the replacement and never observe the deletion.
func podsGone(pods []corev1.Pod, podLabels client.MatchingLabels) wait.Condition {
	uids := make(map[string]bool, len(pods))
	for _, pod := range pods {
		uids[string(pod.UID)] = true
	}
	return wait.Condition{
		Name: fmt.Sprintf("deleted pods %v gone", podLabels),
		Met: func(ctx context.Context, cl client.Reader) (bool, error) {
			var current corev1.PodList
			if err := cl.List(ctx, &current, client.InNamespace(ns), podLabels); err != nil {
				return false, err
			}
			for _, pod := range current.Items {
				if uids[string(pod.UID)] {
					return false, nil
				}
			}
			return true, nil
		},
	}
}

var (
	fluentbitPods = client.MatchingLabels{types.NameLabel: "fluentbit"}
	fluentdPods   = client.MatchingLabels{types.NameLabel: "fluentd", types.ComponentLabel: "fluentd"}
)

// Fluentd always demands a client certificate signed by its CA; tls.verify and
// tls.verifyHostname make Fluent Bit check the server certificate in turn. Fluent Bit always
// holds a valid client certificate, so only its own checks can stop the logs:
//  1. it trusts the wrong CA: nothing arrives;
//  2. it trusts the right CA, but Fluentd's certificate is issued for another name: nothing arrives;
//  3. Fluentd's certificate names its service: the logs arrive.
func TestFluentbitFluentdMutualTLS(t *testing.T) {
	env := harness.New(t).
		WithCluster(release).
		WithRelease(release).
		WithControlNamespace(ns).
		Start()

	ca := newCA(t, "logging-e2e-ca")
	rogueCA := newCA(t, "logging-e2e-rogue-ca")

	svc := fmt.Sprintf("%s-fluentd", loggingName)
	server := issue(t, &x509.Certificate{
		Subject: pkix.Name{CommonName: svc},
		DNSNames: []string{
			svc,
			fmt.Sprintf("%s.%s.svc", svc, ns),
			fmt.Sprintf("%s.%s.svc.cluster.local", svc, ns),
		},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, &ca)
	wrongName := issue(t, &x509.Certificate{
		Subject:     pkix.Name{CommonName: "not-fluentd.example.com"},
		DNSNames:    []string{"not-fluentd.example.com"},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, &ca)
	fluentbitClient := issue(t, &x509.Certificate{
		Subject:     pkix.Name{CommonName: "fluentbit"},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, &ca)

	env.Create(
		tlsSecret(fluentdTLS, ca, server),
		tlsSecret(fluentbitTLS, rogueCA, fluentbitClient),
	)

	tags := "time"
	out := &v1beta1.Output{
		Name: "http", Namespace: ns,
		Spec: v1beta1.OutputSpec{
			HTTPOutput: &output.HTTPOutputConfig{
				Endpoint:    env.Receiver.URL(tag),
				ContentType: "application/json",
				Buffer:      &output.Buffer{Tags: &tags, Timekey: "1s", TimekeyWait: "0s"},
			},
		},
	}
	env.Create(out)
	env.Create(&v1beta1.Flow{
		Name: "flow", Namespace: ns,
		Spec: v1beta1.FlowSpec{
			Match:           []v1beta1.Match{{Select: &v1beta1.Select{Labels: producerLabels}}},
			LocalOutputRefs: []string{out.Name},
		},
	})

	env.Create(&v1beta1.Logging{
		Name: loggingName,
		Spec: v1beta1.LoggingSpec{
			ControlNamespace: ns,
			FluentbitSpec: &v1beta1.FluentbitSpec{
				TLS: &v1beta1.FluentbitTLS{
					Enabled:        new(true),
					SecretName:     fluentbitTLS,
					SharedKey:      sharedKey,
					Verify:         new(true),
					VerifyHostname: new(true),
				},
				ConfigHotReload:   &v1beta1.HotReload{Image: image.ConfigReloader().Spec()},
				BufferVolumeImage: image.NodeExporter().Spec(),
			},
			FluentdSpec: &v1beta1.FluentdSpec{
				TLS: v1beta1.FluentdTLS{
					Enabled:    true,
					SecretName: fluentdTLS,
					SharedKey:  sharedKey,
				},
				Image:               image.Fluentd().Spec(),
				ConfigReloaderImage: image.ConfigReloader().Spec(),
				BufferVolumeImage:   image.NodeExporter().Spec(),
				DisablePvc:          true,
				Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("50m"),
					corev1.ResourceMemory: resource.MustParse("50M"),
				}},
			},
		},
	})

	env.StartLogProducer(ns, producerLabels)

	env.WaitFor(
		wait.Operator(release),
		wait.Producer(producerLabels),
		wait.FluentdAggregator(ns),
		wait.Fluentbit(ns),
	)

	// 1. Fluent Bit does not trust the CA that signed Fluentd's certificate.
	time.Sleep(rejectWindow)
	env.Receiver.MustNotReceive(tag)

	// 2. Right CA, but Fluentd presents a certificate for another name.
	replaceTLS(env, fluentdTLS, ca, wrongName, fluentdPods)
	replaceTLS(env, fluentbitTLS, ca, fluentbitClient, fluentbitPods)
	env.WaitFor(wait.FluentdAggregator(ns), wait.Fluentbit(ns))
	time.Sleep(rejectWindow)
	env.Receiver.MustNotReceive(tag)

	// 3. Fluentd's certificate names its service.
	replaceTLS(env, fluentdTLS, ca, server, fluentdPods)
	env.WaitFor(wait.FluentdAggregator(ns))
	env.Receiver.MustReceive(tag)
}
