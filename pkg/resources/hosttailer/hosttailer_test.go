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

package hosttailer

import (
	"path/filepath"
	"testing"

	"github.com/kube-logging/logging-operator/pkg/resources/volumepath"
	"github.com/kube-logging/logging-operator/pkg/sdk/extensions/api/v1alpha1"
)

func TestContainersSiblingDirs(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
	}{
		{name: "shorter dir first", paths: []string{"/var/log/app.log", "/var/logs/app.log"}},
		{name: "longer dir first", paths: []string{"/var/logs/app.log", "/var/log/app.log"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &HostTailer{}
			for i, p := range tt.paths {
				h.customResource.Spec.FileTailers = append(h.customResource.Spec.FileTailers,
					v1alpha1.FileTailer{Name: string(rune('a' + i)), Path: p})
			}
			tailers := h.MergeTailers()
			pathList := volumepath.Init(h.GatherPathStrings(tailers)).TopLevelPathList().Uniq()
			containers := h.Containers(tailers, pathList.Strings())
			if len(containers) != len(tt.paths) {
				t.Fatalf("got %d containers, want %d", len(containers), len(tt.paths))
			}
			for i, p := range tt.paths {
				dir := filepath.Dir(p)
				found := false
				for _, m := range containers[i].VolumeMounts {
					if m.MountPath == dir && m.Name == volumepath.ConvertFilePath(dir) {
						found = true
					}
				}
				if !found {
					t.Errorf("container tailing %s has mounts %v, want %s", p, containers[i].VolumeMounts, dir)
				}
			}
		})
	}
}
