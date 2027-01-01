---
title: HostTailer
weight: 200
generated_file: true
---

## HostTailerSpec

HostTailerSpec defines the desired state of HostTailer

### enableRecreateWorkloadOnImmutableFieldChange (bool, optional) {#hosttailerspec-enablerecreateworkloadonimmutablefieldchange}

EnableRecreateWorkloadOnImmutableFieldChange enables the operator to recreate the daemonset (and possibly other resource in the future) in case there is a change in an immutable field that otherwise couldn't be managed with a simple update. 


### enableServiceLinks (*bool, optional) {#hosttailerspec-enableservicelinks}

EnableServiceLinks indicates whether information about services should be injected into the pod's environment variables, matching the syntax of Docker links. Defaults to true. 


### fileTailers ([]FileTailer, optional) {#hosttailerspec-filetailers}

List of [file tailers](#filetailer). 


### metrics (*HostTailerMetrics, optional) {#hosttailerspec-metrics}

Expose the Prometheus metrics of the tailers. Disabled when unset. 


### systemdTailers ([]SystemdTailer, optional) {#hosttailerspec-systemdtailers}

List of [systemd tailers](#systemdtailer). 


### workloadOverrides (*types.PodSpecBase, optional) {#hosttailerspec-workloadoverrides}

Override podSpec fields for the given daemonset 


### workloadMetaOverrides (*types.MetaBase, optional) {#hosttailerspec-workloadmetaoverrides}

Override metadata of the created resources 



## HostTailerMetrics

HostTailerMetrics configuration options

### port (int32, required) {#hosttailermetrics-port}

Port of the first tailer. Tailers share the network of the pod, so each one listens on the port after the previous one, file tailers first, then systemd tailers. Disabled tailers keep their port reserved. Metrics are served on the /api/v1/metrics/prometheus path, on IPv4 only. 



## HostTailerStatus

HostTailerStatus defines the observed state of [HostTailer](#hosttailer).


## HostTailer

HostTailer is the Schema for the hosttailers API

###  (metav1.TypeMeta, required) {#hosttailer-}


### metadata (metav1.ObjectMeta, optional) {#hosttailer-metadata}


### spec (HostTailerSpec, optional) {#hosttailer-spec}


### status (HostTailerStatus, optional) {#hosttailer-status}



## HostTailerList

HostTailerList contains a list of [HostTailers](#hosttailer).

###  (metav1.TypeMeta, required) {#hosttailerlist-}


### metadata (metav1.ListMeta, optional) {#hosttailerlist-metadata}


### items ([]HostTailer, required) {#hosttailerlist-items}



## FileTailer

FileTailer configuration options

### buffer_chunk_size (string, optional) {#filetailer-buffer_chunk_size}

Set the buffer chunk size per active filetailer 


### buffer_max_size (string, optional) {#filetailer-buffer_max_size}

Set the limit of the buffer size per active filetailer 


### containerOverrides (*types.ContainerBase, optional) {#filetailer-containeroverrides}

Override container fields for the given tailer 


### disabled (bool, optional) {#filetailer-disabled}

Disable tailing the file 


### image (*tailer.ImageSpec, optional) {#filetailer-image}

Override image field for the given trailer 


### name (string, required) {#filetailer-name}

Name for the tailer 


### path (string, optional) {#filetailer-path}

Path to the loggable file 


### read_from_head (bool, optional) {#filetailer-read_from_head}

Start reading from the head of new log files 


### skip_long_lines (string, optional) {#filetailer-skip_long_lines}

Skip long line when exceeding Buffer_Max_Size 


### verbose (bool, optional) {#filetailer-verbose}

Verbose mode 



## SystemdTailer

SystemdTailer configuration options

### containerOverrides (*types.ContainerBase, optional) {#systemdtailer-containeroverrides}

Override container fields for the given tailer 


### disabled (bool, optional) {#systemdtailer-disabled}

Disable component 


### image (*tailer.ImageSpec, optional) {#systemdtailer-image}

Override image field for the given trailer 


### maxEntries (int, optional) {#systemdtailer-maxentries}

Maximum entries to read when starting to tail logs to avoid high pressure 


### name (string, required) {#systemdtailer-name}

Name for the tailer 


### path (string, optional) {#systemdtailer-path}

Override systemd log path 


### systemdFilter (string, optional) {#systemdtailer-systemdfilter}

Filter to select systemd unit example: kubelet.service 


### verbose (bool, optional) {#systemdtailer-verbose}

Verbose mode 



