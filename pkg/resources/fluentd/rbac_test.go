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

package fluentd

import (
	"testing"

	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/kube-logging/logging-operator/pkg/sdk/logging/api/v1beta1"
)

func newRBACTestReconciler(security *v1beta1.Security) *Reconciler {
	logging := &v1beta1.Logging{}
	logging.Name = "test"
	logging.Spec.ControlNamespace = "logging"

	return &Reconciler{
		Logging:     logging,
		fluentdSpec: &v1beta1.FluentdSpec{Security: security},
	}
}

type rbacBuilder func() (runtime.Object, reconciler.DesiredState, error)

func builders(r *Reconciler) map[string]rbacBuilder {
	return map[string]rbacBuilder{
		"serviceAccount":     r.serviceAccount,
		"role":               r.role,
		"roleBinding":        r.roleBinding,
		"sccRole":            r.sccRole,
		"sccRoleBinding":     r.sccRoleBinding,
		"clusterRole":        r.clusterRole,
		"clusterRoleBinding": r.clusterRoleBinding,
	}
}

// A Logging that references a deleted FluentdConfig falls back to an inline
// FluentdSpec that has not been defaulted, so Security is nil. None of the
// RBAC builders may panic in that case, and they must behave like the defaults
// (RBAC enabled, SCC disabled, default service account).
func TestRBACBuildersWithNilSecurity(t *testing.T) {
	r := newRBACTestReconciler(nil)

	for name, build := range builders(r) {
		obj, state, err := build()
		require.NoErrorf(t, err, "builder %s returned an error", name)
		require.NotNilf(t, obj, "builder %s returned a nil object", name)

		expectedState := reconciler.StatePresent
		switch name {
		case "sccRole", "sccRoleBinding":
			expectedState = reconciler.StateAbsent
		}
		assert.Equalf(t, expectedState, state, "builder %s returned an unexpected state", name)
	}

	sa, _, err := r.serviceAccount()
	require.NoError(t, err)
	serviceAccount, ok := sa.(*corev1.ServiceAccount)
	require.True(t, ok)
	assert.Equal(t, "test-fluentd", serviceAccount.Name)
	assert.Equal(t, "logging", serviceAccount.Namespace)
}

// A Logging that falls back to its inline FluentdSpec can still reference a
// FluentdConfig that was just deleted, so Logging.SetDefaults skipped defaulting
// it. The reconciler must default it before any Security field is dereferenced.
func TestEnsureFluentdDefaultsWithNilSecurity(t *testing.T) {
	r := newRBACTestReconciler(nil)

	require.NoError(t, r.ensureFluentdDefaults())
	require.NotNil(t, r.fluentdSpec.Security)
	require.NotNil(t, r.fluentdSpec.Security.RoleBasedAccessControlCreate)
	assert.True(t, *r.fluentdSpec.Security.RoleBasedAccessControlCreate)
}

// An explicitly configured Security block keeps the previous behaviour.
func TestRBACBuildersPreserveExplicitSecurity(t *testing.T) {
	disabled := false
	enabled := true

	t.Run("RBAC disabled", func(t *testing.T) {
		r := newRBACTestReconciler(&v1beta1.Security{RoleBasedAccessControlCreate: &disabled})

		_, state, err := r.role()
		require.NoError(t, err)
		assert.Equal(t, reconciler.StateAbsent, state)

		_, state, err = r.serviceAccount()
		require.NoError(t, err)
		assert.Equal(t, reconciler.StateAbsent, state)
	})

	t.Run("OpenShift SCC enabled", func(t *testing.T) {
		r := newRBACTestReconciler(&v1beta1.Security{
			RoleBasedAccessControlCreate: &enabled,
			CreateOpenShiftSCC:           &enabled,
		})

		_, state, err := r.sccRole()
		require.NoError(t, err)
		assert.Equal(t, reconciler.StatePresent, state)
	})

	t.Run("custom service account", func(t *testing.T) {
		r := newRBACTestReconciler(&v1beta1.Security{
			RoleBasedAccessControlCreate: &enabled,
			ServiceAccount:               "custom",
		})

		_, state, err := r.serviceAccount()
		require.NoError(t, err)
		assert.Equal(t, reconciler.StateAbsent, state)
		assert.Equal(t, "custom", r.getServiceAccount())
	})
}
