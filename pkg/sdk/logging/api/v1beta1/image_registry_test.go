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

package v1beta1

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplaceImageRegistry(t *testing.T) {
	tests := []struct {
		registry string
		image    string
		expected string
	}{
		{"", "ghcr.io/fluent/fluent-bit", "ghcr.io/fluent/fluent-bit"},
		{"mirror.example.com", "ghcr.io/fluent/fluent-bit", "mirror.example.com/fluent/fluent-bit"},
		{"mirror.example.com/", "docker.io/library/busybox", "mirror.example.com/library/busybox"},
		{"mirror.example.com/ghcr", "ghcr.io/kube-logging/eventrouter:1.0.1", "mirror.example.com/ghcr/kube-logging/eventrouter:1.0.1"},
		{"localhost:5000", "registry.k8s.io/pause", "localhost:5000/pause"},
		{"mirror.example.com", "host:5000/org/x", "mirror.example.com/org/x"},
		{"mirror.example.com", "localhost/pause", "mirror.example.com/pause"},
		{"mirror.example.com", "fluent/fluent-bit", "mirror.example.com/fluent/fluent-bit"},
		{"mirror.example.com", "busybox", "mirror.example.com/busybox"},
	}
	for _, test := range tests {
		assert.Equal(t, test.expected, ReplaceImageRegistry(test.registry, test.image), "registry %q, image %q", test.registry, test.image)
	}
}

func TestNormalizeImageRegistry(t *testing.T) {
	valid := map[string]string{
		"":                              "",
		"mirror.example.com":            "mirror.example.com",
		"mirror.example.com/":           "mirror.example.com",
		"mirror.example.com/ghcr":       "mirror.example.com/ghcr",
		"harbor.example.com:5000/a/b-c": "harbor.example.com:5000/a/b-c",
		"harbor:5000":                   "harbor:5000",
		"localhost":                     "localhost",
		"localhost:5000/mirror":         "localhost:5000/mirror",
		"10.0.0.1:5000":                 "10.0.0.1:5000",
	}
	for registry, expected := range valid {
		normalized, err := normalizeImageRegistry(registry)
		require.NoError(t, err, "registry %q", registry)
		assert.Equal(t, expected, normalized, "registry %q", registry)
	}

	invalid := []string{
		"https://mirror.example.com",
		"mirror.example.com//",
		"mirror.example.com//ghcr",
		" mirror.example.com",
		"mirror.example.com\n",
		"mirror example.com",
		"harbor",
		"harbor/ghcr",
		"/ghcr",
		"mirror.example.com:port",
		"-mirror.example.com",
		"mirror.example.com/GHCR",
	}
	for _, registry := range invalid {
		_, err := normalizeImageRegistry(registry)
		assert.Error(t, err, "registry %q", registry)
	}
}

func TestSetDefaultImageRegistryKeepsPreviousOnError(t *testing.T) {
	require.NoError(t, SetDefaultImageRegistry("mirror.example.com/"))
	t.Cleanup(func() { require.NoError(t, SetDefaultImageRegistry("")) })
	assert.Equal(t, "mirror.example.com", defaultImageRegistry)

	require.Error(t, SetDefaultImageRegistry("https://other.example.com"))
	assert.Equal(t, "mirror.example.com", defaultImageRegistry)
}

func TestSetDefaultsWithDefaultImageRegistry(t *testing.T) {
	const registry = "mirror.example.com"
	require.NoError(t, SetDefaultImageRegistry(registry))
	t.Cleanup(func() { require.NoError(t, SetDefaultImageRegistry("")) })

	fluentd := &FluentdSpec{}
	require.NoError(t, fluentd.SetDefaults())
	fluentbit := &FluentbitSpec{ConfigHotReload: &HotReload{}}
	require.NoError(t, FluentBitDefaults(fluentbit))
	syslogNG := &SyslogNGSpec{}
	syslogNG.SetDefaults()

	tests := []struct {
		name              string
		repository        string
		defaultRepository string
	}{
		{"fluentd image", fluentd.Image.Repository, DefaultFluentdImageRepository},
		{"fluentd volume mod image", fluentd.VolumeModImage.Repository, DefaultFluentdVolumeModeImageRepository},
		{"fluentd config reloader image", fluentd.ConfigReloaderImage.Repository, DefaultFluentdConfigReloaderImageRepository},
		{"fluentd buffer volume image", fluentd.BufferVolumeImage.Repository, DefaultFluentdBufferVolumeImageRepository},
		{"fluentd drain watch image", fluentd.Scaling.Drain.Image.Repository, DefaultFluentdDrainWatchImageRepository},
		{"fluentd drain pause image", fluentd.Scaling.Drain.PauseImage.Repository, DefaultFluentdDrainPauseImageRepository},
		{"fluent bit image", fluentbit.Image.Repository, DefaultFluentbitImageRepository},
		{"fluent bit buffer volume image", fluentbit.BufferVolumeImage.Repository, DefaultFluentbitBufferVolumeImageRepository},
		{"fluent bit hot reload image", fluentbit.ConfigHotReload.Image.Repository, DefaultFluentbitConfigReloaderImageRepository},
		{"syslog-ng image", syslogNG.SyslogNGImage.Repository, defaultSyslogngImageRepository},
		{"syslog-ng config reloader image", syslogNG.ConfigReloadImage.Repository, defaultConfigReloaderImageRepository},
		{"syslog-ng metrics exporter image", syslogNG.MetricsExporterImage.Repository, defaultPrometheusExporterImageRepository},
		{"syslog-ng buffer volume metrics image", syslogNG.BufferVolumeMetricsImage.Repository, defaultBufferVolumeImageRepository},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.True(t, strings.HasPrefix(test.repository, registry+"/"), "repository %q", test.repository)
			assert.Equal(t, ReplaceImageRegistry(registry, test.defaultRepository), test.repository)
		})
	}
}

func TestSetDefaultsKeepsExplicitImages(t *testing.T) {
	require.NoError(t, SetDefaultImageRegistry("mirror.example.com"))
	t.Cleanup(func() { require.NoError(t, SetDefaultImageRegistry("")) })

	fluentd := &FluentdSpec{Image: ImageSpec{Repository: "my.registry/custom/fluentd"}}
	require.NoError(t, fluentd.SetDefaults())
	assert.Equal(t, "my.registry/custom/fluentd", fluentd.Image.Repository)

	fluentbit := &FluentbitSpec{Image: ImageSpec{Repository: "my.registry/custom/fluent-bit"}}
	require.NoError(t, FluentBitDefaults(fluentbit))
	assert.Equal(t, "my.registry/custom/fluent-bit", fluentbit.Image.Repository)

	syslogNG := &SyslogNGSpec{SyslogNGImage: &BasicImageSpec{Repository: "my.registry/custom/axosyslog"}}
	syslogNG.SetDefaults()
	assert.Equal(t, "my.registry/custom/axosyslog", syslogNG.SyslogNGImage.Repository)
}
