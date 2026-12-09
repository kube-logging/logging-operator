// Copyright © 2022 Cisco Systems, Inc. and/or its affiliates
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

package syslogng

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"emperror.dev/errors"
	"github.com/cisco-open/operator-tools/pkg/merge"
	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/cisco-open/operator-tools/pkg/types"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/kube-logging/logging-operator/pkg/resources/kubetool"
	"github.com/kube-logging/logging-operator/pkg/resources/model"
	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

func (r *Reconciler) statefulset() (runtime.Object, reconciler.DesiredState, error) {
	containers := []corev1.Container{
		syslogNGContainer(r.syslogNGSpec),
		configReloadContainer(r.syslogNGSpec),
	}
	if c := r.syslogNGMetricsSidecarContainer(); c != nil {
		containers = append(containers, *c)
	}

	selectorLabels := r.Logging.GetSyslogNGLabels(ComponentSyslogNG)
	podLabels := make(map[string]string, len(selectorLabels)+1)
	maps.Copy(podLabels, selectorLabels)
	podLabels[types.InstanceLabel] = r.Logging.GetName()

	desired := &appsv1.StatefulSet{
		ObjectMeta: r.Logging.SyslogNGObjectMeta(StatefulSetName, ComponentSyslogNG, r.syslogNGConfig),
		Spec: appsv1.StatefulSetSpec{
			PodManagementPolicy: appsv1.OrderedReadyPodManagement,
			Selector: &metav1.LabelSelector{
				MatchLabels: selectorLabels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: podLabels,
					Annotations: map[string]string{
						"fluentbit.io/exclude": "true",
					},
				},
				Spec: corev1.PodSpec{
					Containers:                    containers,
					Volumes:                       r.generateVolume(),
					TerminationGracePeriodSeconds: r.syslogNGSpec.TerminationGracePeriodSeconds,
					EnableServiceLinks:            r.syslogNGSpec.EnableServiceLinks,
					SecurityContext: &corev1.PodSecurityContext{
						FSGroup: new(int64(101)),
					},
				},
			},
			ServiceName: r.Logging.QualifiedName(ServiceName + "-headless"),
		},
	}
	if !r.syslogNGSpec.SkipRBACCreate {
		desired.Spec.Template.Spec.ServiceAccountName = r.getServiceAccountName()
	}
	err := merge.Merge(desired, r.syslogNGSpec.StatefulSetOverrides)
	if err != nil {
		return desired, reconciler.StatePresent, errors.WrapIf(err, "unable to merge overrides to base object")
	}

	// HACK: try to _guess_ if user has configured a persistent volume for buffers and move syslog-ng's persist file there
	buffersVolumeName := "buffers"
	if r.syslogNGSpec.BufferVolumeMetrics != nil && r.syslogNGSpec.BufferVolumeMetrics.IsEnabled() {
		if name := r.syslogNGSpec.BufferVolumeMetrics.MountName; name != "" {
			buffersVolumeName = name
		}
	}

	syslogngContainer := kubetool.FindContainerByName(desired.Spec.Template.Spec.Containers, ContainerName)
	if mnt := kubetool.FindVolumeMountByName(syslogngContainer.VolumeMounts, buffersVolumeName); mnt != nil {
		if !sliceAny(syslogngContainer.Args, func(arg string) bool { return strings.Contains(arg, "--persist-file") }) {
			syslogngContainer.Args = append(syslogngContainer.Args,
				"--persist-file", filepath.Join(mnt.MountPath, "/syslog-ng.persist"))
		}

		if c := r.bufferMetricsSidecarContainer(); c != nil {
			desired.Spec.Template.Spec.Containers = append(desired.Spec.Template.Spec.Containers, *c)
		}
	}

	// keep the replicas of an external scaler (HPA, KEDA) when the overrides do not set them
	beforeUpdateHook := reconciler.DesiredStateHook(func(current runtime.Object) error {
		if s, ok := current.(*appsv1.StatefulSet); ok {
			if desired.Spec.Replicas == nil {
				desired.Spec.Replicas = s.Spec.Replicas
			}
		} else {
			return errors.Errorf("failed to cast statefulset object %+v", current)
		}
		return nil
	})

	return desired, beforeUpdateHook, nil
}

func syslogNGContainer(spec *v1beta1.SyslogNGSpec) corev1.Container {
	return corev1.Container{
		Name:            ContainerName,
		Image:           spec.SyslogNGImage.RepositoryWithTag(),
		ImagePullPolicy: corev1.PullIfNotPresent,
		Ports: []corev1.ContainerPort{{
			Name:          "syslog-ng-tcp",
			ContainerPort: ServicePort,
			Protocol:      corev1.ProtocolTCP,
		}},
		Args: []string{
			"--cfgfile=" + configDir + "/" + configKey,
			"--control=" + socketPath,
			"--no-caps",
			"-Fe",
		},
		VolumeMounts: generateVolumeMounts(spec),
		Resources: corev1.ResourceRequirements{
			Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("400M"),
				corev1.ResourceCPU:    resource.MustParse("1000m"),
			},
			Requests: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("100M"),
				corev1.ResourceCPU:    resource.MustParse("500m"),
			},
		},
		Env: []corev1.EnvVar{{Name: "BUFFER_PATH", Value: BufferPath}},
		LivenessProbe: &corev1.Probe{
			Exec: &corev1.ExecAction{
				Command: []string{"/usr/sbin/syslog-ng-ctl", "--control=/tmp/syslog-ng/syslog-ng.ctl", "query", "get", "global.sdata_updates.processed"},
			},
			InitialDelaySeconds: 30,
			TimeoutSeconds:      0,
			PeriodSeconds:       10,
			SuccessThreshold:    0,
			FailureThreshold:    3,
		},
		ReadinessProbe: generateReadinessCheck(spec),
	}
}

func generatePortsBufferVolumeMetrics(spec *v1beta1.SyslogNGSpec) []corev1.ContainerPort {
	port := int32(defaultBufferVolumeMetricsPort)
	if spec.BufferVolumeMetrics.Port != 0 {
		port = spec.BufferVolumeMetrics.Port
	}
	return []corev1.ContainerPort{
		{
			Name:          "buffer-metrics",
			ContainerPort: port,
			Protocol:      corev1.ProtocolTCP,
		},
	}
}

func generateVolumeMounts(spec *v1beta1.SyslogNGSpec) []corev1.VolumeMount {
	res := []corev1.VolumeMount{
		{
			Name:      configVolumeName,
			MountPath: configDir,
		},
	}
	if spec != nil && spec.TLS.Enabled {
		res = append(res, corev1.VolumeMount{
			Name:      tlsVolumeName,
			MountPath: "/syslog-ng/tls/",
		})
	}
	if spec != nil {
		res = append(res, corev1.VolumeMount{
			Name:      socketVolumeName,
			MountPath: "/tmp/syslog-ng",
		})
		res = append(res, corev1.VolumeMount{
			Name:      outputSecretName,
			MountPath: OutputSecretPath,
		})
	}

	return res
}

func (r *Reconciler) generateVolume() (v []corev1.Volume) {
	v = []corev1.Volume{
		{
			Name: configVolumeName,
			Secret: &corev1.SecretVolumeSource{
				SecretName: r.Logging.QualifiedName(configSecretName),
			},
		},
	}
	if r.syslogNGSpec.TLS.Enabled {
		tlsRelatedVolume := corev1.Volume{
			Name: tlsVolumeName,
			Secret: &corev1.SecretVolumeSource{
				SecretName: r.syslogNGSpec.TLS.SecretName,
			},
		}
		v = append(v, tlsRelatedVolume)
	}
	socketVolume := corev1.Volume{
		Name: socketVolumeName,
		EmptyDir: &corev1.EmptyDirVolumeSource{
			Medium:    corev1.StorageMediumDefault,
			SizeLimit: nil,
		},
	}
	v = append(v, socketVolume)
	outputSecretVolume := corev1.Volume{
		Name: outputSecretName,
		Secret: &corev1.SecretVolumeSource{
			SecretName: r.Logging.QualifiedName(outputSecretName),
		},
	}
	v = append(v, outputSecretVolume)
	return
}

func (r *Reconciler) syslogNGMetricsSidecarContainer() *corev1.Container {
	if r.syslogNGSpec.Metrics != nil && r.syslogNGSpec.Metrics.IsEnabled() {
		return &corev1.Container{
			Name:            "exporter",
			ImagePullPolicy: corev1.PullIfNotPresent,
			Image:           r.syslogNGSpec.MetricsExporterImage.RepositoryWithTag(),
			Ports: []corev1.ContainerPort{
				{
					Name:          metricsPortName,
					ContainerPort: metricsPortNumber,
					Protocol:      corev1.ProtocolTCP,
				},
			},
			Args: []string{
				"--socket.path=/tmp/syslog-ng.ctl",
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      socketVolumeName,
					MountPath: "/tmp",
				},
			},
		}
	}
	return nil
}

func (r *Reconciler) bufferMetricsSidecarContainer() *corev1.Container {
	if r.syslogNGSpec.BufferVolumeMetrics != nil && r.syslogNGSpec.BufferVolumeMetrics.IsEnabled() {
		port := int32(defaultBufferVolumeMetricsPort)
		if r.syslogNGSpec.BufferVolumeMetrics.Port != 0 {
			port = r.syslogNGSpec.BufferVolumeMetrics.Port
		}
		// An unset bind keeps the wildcard address, which listens on both families.
		portParam := fmt.Sprintf("--web.listen-address=%s:%d", r.syslogNGSpec.BufferVolumeMetrics.Bind, port)
		args := []string{portParam, "--collector.disable-defaults", "--collector.filesystem", "--collector.textfile", "--collector.textfile.directory=/prometheus/node_exporter/textfile_collector/"}

		nodeExporterCmd := fmt.Sprintf("nodeexporter -> ./bin/node_exporter %v", strings.Join(args, " "))
		bufferSizeCmd := "buffersize -> /prometheus/buffer-size.sh"

		securityContext := &corev1.SecurityContext{
			RunAsNonRoot:             new(true),
			RunAsUser:                new(int64(65534)),
			RunAsGroup:               new(int64(65534)),
			AllowPrivilegeEscalation: new(false),
			Capabilities: &corev1.Capabilities{
				Drop: []corev1.Capability{"ALL"},
			},
		}

		return &corev1.Container{
			Name:            "buffer-metrics-sidecar",
			Image:           r.syslogNGSpec.BufferVolumeMetricsImage.RepositoryWithTag(),
			ImagePullPolicy: corev1.PullIfNotPresent,
			Args: []string{
				// This pod already has something on the runner's default metrics
				// port, and the runner's own metrics are not scraped here.
				"--metrics-port", "0",
				"--port", "7358",
				"--exec", nodeExporterCmd,
				"--exec", bufferSizeCmd,
			},
			Env: []corev1.EnvVar{
				{
					Name:  "BUFFER_PATH",
					Value: BufferPath,
				},
			},
			Ports: generatePortsBufferVolumeMetrics(r.syslogNGSpec),
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      r.syslogNGSpec.BufferVolumeMetrics.MountName,
					MountPath: BufferPath,
				},
			},
			Resources:       r.syslogNGSpec.BufferVolumeMetricsResources,
			SecurityContext: securityContext,
			LivenessProbe:   r.syslogNGSpec.BufferVolumeMetricsLivenessProbe,
		}
	}
	return nil
}

func generateReadinessCheck(spec *v1beta1.SyslogNGSpec) *corev1.Probe {
	if spec.ReadinessDefaultCheck.BufferFreeSpace || spec.ReadinessDefaultCheck.BufferFileNumber {
		check := []string{"/bin/sh", "-c"}
		bash := []string{}
		if spec.ReadinessDefaultCheck.BufferFreeSpace {
			if spec.ReadinessDefaultCheck.BufferFreeSpaceThreshold == 0 {
				spec.ReadinessDefaultCheck.BufferFreeSpaceThreshold = 90
			}
			bash = append(bash,
				fmt.Sprintf("FREESPACE_THRESHOLD=%d", spec.ReadinessDefaultCheck.BufferFreeSpaceThreshold),
				"FREESPACE_CURRENT=$(df -h $BUFFER_PATH  | grep / | awk '{ print $5}' | sed 's/%//g')",
				"if [ \"$FREESPACE_CURRENT\" -gt \"$FREESPACE_THRESHOLD\" ] ; then exit 1; fi",
			)
		}
		if spec.ReadinessDefaultCheck.BufferFileNumber {
			if spec.ReadinessDefaultCheck.BufferFileNumberMax == 0 {
				spec.ReadinessDefaultCheck.BufferFileNumberMax = 5000
			}

			bash = append(bash,
				fmt.Sprintf("MAX_FILE_NUMBER=%d", spec.ReadinessDefaultCheck.BufferFileNumberMax),
				"FILE_NUMBER_CURRENT=$(find $BUFFER_PATH -type f -name *.buffer | wc -l)",
				"if [ \"$FILE_NUMBER_CURRENT\" -gt \"$MAX_FILE_NUMBER\" ] ; then exit 1; fi",
			)
		}
		if spec.ReadinessDefaultCheck.InitialDelaySeconds == 0 {
			spec.ReadinessDefaultCheck.InitialDelaySeconds = 5
		}
		if spec.ReadinessDefaultCheck.TimeoutSeconds == 0 {
			spec.ReadinessDefaultCheck.TimeoutSeconds = 3
		}
		if spec.ReadinessDefaultCheck.PeriodSeconds == 0 {
			spec.ReadinessDefaultCheck.PeriodSeconds = 30
		}
		if spec.ReadinessDefaultCheck.SuccessThreshold == 0 {
			spec.ReadinessDefaultCheck.SuccessThreshold = 3
		}
		if spec.ReadinessDefaultCheck.FailureThreshold == 0 {
			spec.ReadinessDefaultCheck.FailureThreshold = 1
		}

		return &corev1.Probe{
			Exec: &corev1.ExecAction{
				Command: append(check, strings.Join(bash, "\n")),
			},
			InitialDelaySeconds: spec.ReadinessDefaultCheck.InitialDelaySeconds,
			TimeoutSeconds:      spec.ReadinessDefaultCheck.TimeoutSeconds,
			PeriodSeconds:       spec.ReadinessDefaultCheck.PeriodSeconds,
			SuccessThreshold:    spec.ReadinessDefaultCheck.SuccessThreshold,
			FailureThreshold:    spec.ReadinessDefaultCheck.FailureThreshold,
		}
	}
	return nil
}

func configReloadContainer(spec *v1beta1.SyslogNGSpec) corev1.Container {
	// TODO: ADD TLS reload watch
	container := corev1.Container{
		Name:            "config-reloader",
		Image:           spec.ConfigReloadImage.RepositoryWithTag(),
		ImagePullPolicy: corev1.PullIfNotPresent,
		Args: []string{
			// Metrics land on the port the Service exposes and the ServiceMonitor
			// scrapes. The command API keeps its own default and stays on loopback.
			"-metrics-port", fmt.Sprint(model.ConfigReloaderMetricsPort),
			"-cfgjson",
			generateConfigReloaderConfig(configDir, OutputSecretPath),
		},
		Ports: model.GeneratePortsConfigReloader(),
		// A watch that fails to register leaves this container Running while it
		// silently never reloads again. readyz is 503 in that state.
		ReadinessProbe: &corev1.Probe{
			HTTPGet: &corev1.HTTPGetAction{
				Path: "/readyz",
				Port: intstr.FromString(model.ConfigReloaderMetricsPortName),
			},
			PeriodSeconds:    10,
			FailureThreshold: 3,
		},
		VolumeMounts: generateVolumeMounts(spec),
	}

	return container
}

func generateConfigReloaderConfig(configDir, outputSecretDir string) string {
	return fmt.Sprintf(`
	{
		"events": {
		  "onFileCreate": {
			"%s" : [
			  {
				"exec": {
				  "key": "info",
				  "command": "echo $(date) config secret changed!"
				}
			  },
			  {
				"exec": {
					"key": "reload",
					"command": "echo RELOAD | socat - UNIX-CONNECT:%s"
				}
			  }
			],
			"%s" :
			[
			  {
				"exec": {
				  "key": "output-secret-info",
				  "command": "echo $(date) output secret changed!"
				}
			  },
			  {
				"exec": {
					"key": "output-secret-reload",
					"command": "echo RELOAD | socat - UNIX-CONNECT:%s"
				}
			  }
			]
		  }
		}
	  }
	`, filepath.Join(configDir, "..data"), socketPath, filepath.Join(outputSecretDir, "..data"), socketPath)
}

func sliceAny[S ~[]E, E any](s S, fn func(E) bool) bool {
	return slices.ContainsFunc(s, fn)
}
