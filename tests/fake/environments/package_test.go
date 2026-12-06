/*
Copyright 2025 The BlanketOps Authors.
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package environments

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	environmentsv1 "github.com/blanketops/environments-api/api/environments/v1alpha1"
	envctrl "github.com/blanketops/environments-controller/pkg/controller/environments"
	envruntime "github.com/blanketops/environments-controller/pkg/runtime"
	"github.com/blanketops/environments/core/command"
	"github.com/blanketops/environments/core/engine"
	"github.com/blanketops/environments/core/registry"

	// test data — apimachinery types we built
	testdata "github.com/blanketops/environments-tests/tests/data/environments"
)

// -----------------------------------------------------------------------------
// Fake Package Domain (correct seam)
//
// This is the ONLY thing we fake.
// The controller, registry, engine, and command flow are all real.
// -----------------------------------------------------------------------------

type FakePackageDomain struct {
	Called bool
	Cmd    command.Command
	Err    error
}

func (f *FakePackageDomain) CanCreate(obj client.Object) bool { return true }
func (f *FakePackageDomain) CanDelete(obj client.Object) bool { return true }
func (f *FakePackageDomain) CanUpdate(obj client.Object, old client.Object) bool {
	return true
}

func (f *FakePackageDomain) Handle(ctx context.Context, cmd command.Command) error {
	f.Called = true
	f.Cmd = cmd
	return f.Err
}

func (f *FakePackageDomain) GVK() schema.GroupVersionKind {
	return environmentsv1.GroupVersion.WithKind("Package")
}

// Note: testLogger is declared in build_controller_test.go — same package, no redeclaration.

// -----------------------------------------------------------------------------
// Test helpers
// -----------------------------------------------------------------------------

func newPackageReconciler(domain *FakePackageDomain) *envctrl.PackageReconciler {
	reg := registry.NewRegistry()
	reg.RegisterDomain(
		environmentsv1.GroupVersion.WithKind("Package"),
		domain,
	)

	eng := engine.NewEngine(reg, testLogger)

	return &envctrl.PackageReconciler{
		Client:   k8sClient,
		Scheme:   k8sClient.Scheme(),
		Runtime:  &envruntime.Runtime{Registry: reg, Engine: eng},
		Log:      testLogger,
		Recorder: events.NewFakeRecorder(32),
	}
}

// packageFromData converts a testdata.PackageData into the API type
// the controller expects. Single conversion point — nothing scattered across tests.
//
// Package.Spec is an opaque contract (Spec.Contract runtime.RawExtension) —
// the resolver parses it as raw JSON, not typed Go struct fields. testdata's
// PackageContract already carries the correct json tags for that raw
// contract shape, so this just marshals it directly.
func packageFromData(d *testdata.PackageData) *environmentsv1.Package {
	raw, err := json.Marshal(d.Spec.Contract)
	if err != nil {
		panic(fmt.Sprintf("marshal package contract: %v", err))
	}
	return &environmentsv1.Package{
		ObjectMeta: d.ObjectMeta,
		Spec: environmentsv1.PackageSpec{
			Contract: runtime.RawExtension{Raw: raw},
		},
	}
}

// -----------------------------------------------------------------------------
// Package Controller Tests
// -----------------------------------------------------------------------------

var _ = Describe("Package Controller", func() {
	ctx := context.Background()

	const testNamespace = defaultNamespace

	// -------------------------------------------------------------------------
	// BASIC BEHAVIOUR
	// -------------------------------------------------------------------------

	Context("Basic reconciliation behaviour", func() {
		const name = "test-package-basic"

		key := types.NamespacedName{
			Name:      name,
			Namespace: testNamespace,
		}

		BeforeEach(func() {
			pkg := &environmentsv1.Package{}
			err := k8sClient.Get(ctx, key, pkg)
			if errors.IsNotFound(err) || !pkg.DeletionTimestamp.IsZero() {
				if !pkg.DeletionTimestamp.IsZero() {
					Expect(k8sClient.Delete(ctx, pkg)).To(Succeed())
					Eventually(func() bool {
						err := k8sClient.Get(ctx, key, &environmentsv1.Package{})
						return errors.IsNotFound(err)
					}, 10*time.Second, 500*time.Millisecond).Should(BeTrue())
				}
				p := packageFromData(testdata.NewPackageData(name, testNamespace, "for-kaniko-app"))
				controllerutil.AddFinalizer(p, "environments.blanketops.dev/package-finalizer")
				Expect(
					k8sClient.Create(ctx, p),
				).To(Succeed())
			}
		})

		AfterEach(func() {
			pkg := &environmentsv1.Package{}
			if err := k8sClient.Get(ctx, key, pkg); err == nil {
				_ = k8sClient.Delete(ctx, pkg)
				// The real reconciler's finalizer gate runs regardless of which
				// domain is injected — nothing else is watching this cluster
				// during these tests, so drive the delete path once more here
				// or the object is stuck in Terminating forever.
				_, _ = newPackageReconciler(&FakePackageDomain{}).Reconcile(ctx, reconcile.Request{NamespacedName: key})
			}
		})

		It("routes the Package update through the engine to the Package domain", func() {
			domain := &FakePackageDomain{}
			reconciler := newPackageReconciler(domain)

			// First reconcile on a brand-new object only adds the finalizer
			// and returns — the domain isn't invoked until the next pass.
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: key})

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: key,
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(domain.Called).To(BeTrue())
			Expect(domain.Cmd.GVK.Kind).To(Equal("Package"))
			Expect(domain.Cmd.Type).To(Equal(command.CmdUpdate))
			Expect(domain.Cmd.Obj).NotTo(BeNil())
		})

		It("is idempotent when reconciling the same Package multiple times", func() {
			domain := &FakePackageDomain{}
			reconciler := newPackageReconciler(domain)

			for range 2 {
				_, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: key,
				})
				Expect(err).NotTo(HaveOccurred())
			}

			Expect(domain.Called).To(BeTrue())
			Expect(domain.Cmd.Type).To(Equal(command.CmdUpdate))
		})

		It("returns an error when the Package domain fails", func() {
			domain := &FakePackageDomain{
				Err: fmt.Errorf("package domain failure"),
			}
			reconciler := newPackageReconciler(domain)

			// First reconcile on a brand-new object only adds the finalizer
			// and returns — the domain isn't invoked until the next pass.
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: key})

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: key,
			})

			Expect(err).To(HaveOccurred())
			Expect(domain.Called).To(BeTrue())
		})
	})

	// -------------------------------------------------------------------------
	// RECONCILIATION STRATEGY ROUTING
	// Package strategies are kustomization | helm —
	// not build strategies. Fixed from the copy-paste.
	// -------------------------------------------------------------------------

	Context("Package reconciliation strategy routing", func() {
		type packageTestCase struct {
			name        string
			strategy    string
			kappDiff    bool
			stateBranch string
			statePath   string
		}

		DescribeTable(
			"routes Package with correct reconciliation strategy to the domain",
			func(tc packageTestCase) {
				key := types.NamespacedName{
					Name:      tc.name,
					Namespace: testNamespace,
				}

				d := testdata.NewPackageData(tc.name, testNamespace, "for-kaniko-app")
				d.Spec.Contract.StateRepository.Strategy = tc.strategy
				d.Spec.Contract.DiffEnabled = tc.kappDiff
				d.Spec.Contract.StateRepository.Ref = tc.stateBranch
				d.Spec.Contract.StateRepository.Path = tc.statePath

				Expect(k8sClient.Create(ctx, packageFromData(d))).To(Succeed())
				DeferCleanup(func() {
					pkg := &environmentsv1.Package{}
					if err := k8sClient.Get(ctx, key, pkg); err == nil {
						_ = k8sClient.Delete(ctx, pkg)
						// The real reconciler's finalizer gate runs regardless of which
						// domain is injected — nothing else is watching this cluster
						// during these tests, so drive the delete path once more here
						// or the object is stuck in Terminating forever.
						_, _ = newPackageReconciler(&FakePackageDomain{}).Reconcile(ctx, reconcile.Request{NamespacedName: key})
					}
				})

				domain := &FakePackageDomain{}
				reconciler := newPackageReconciler(domain)

				// First reconcile on a brand-new object only adds the finalizer
				// and returns — the domain isn't invoked until the next pass.
				_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: key})

				_, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: key,
				})

				Expect(err).NotTo(HaveOccurred())
				Expect(domain.Called).To(BeTrue())

				cmd := domain.Cmd
				Expect(cmd.GVK.Kind).To(Equal("Package"))
				Expect(cmd.Type).To(Equal(command.CmdUpdate))

				pkgObj, ok := cmd.Obj.(*environmentsv1.Package)
				Expect(ok).To(BeTrue())

				var contract testdata.PackageContract
				Expect(json.Unmarshal(pkgObj.Spec.Contract.Raw, &contract)).To(Succeed())
				Expect(contract.StateRepository.Strategy).To(Equal(tc.strategy))
				Expect(contract.DiffEnabled).To(Equal(tc.kappDiff))
				Expect(contract.StateRepository.Ref).To(Equal(tc.stateBranch))
				Expect(contract.StateRepository.Path).To(Equal(tc.statePath))
				Expect(contract.Repository.CredentialsSecret).To(Equal("git-ssh-credentials-packages"))
			},

			Entry("kustomization — kapp-diff enabled", packageTestCase{
				name:        "pkg-kustomize-diff",
				strategy:    strategyKustomization,
				kappDiff:    true,
				stateBranch: "master",
				statePath:   "./clusters/dev",
			}),
			Entry("kustomization — kapp-diff disabled", packageTestCase{
				name:        "pkg-kustomize-no-diff",
				strategy:    strategyKustomization,
				kappDiff:    false,
				stateBranch: "master",
				statePath:   "./clusters/dev",
			}),
			Entry("kustomization — staging branch", packageTestCase{
				name:        "pkg-kustomize-staging",
				strategy:    strategyKustomization,
				kappDiff:    true,
				stateBranch: "main",
				statePath:   "./clusters/staging",
			}),
		)
	})

	// -------------------------------------------------------------------------
	// ENABLED / DISABLED
	// -------------------------------------------------------------------------

	Context("Package enabled flag", func() {
		It("routes a disabled Package through the domain — reconciliation suspended, not deleted", func() {
			const name = "pkg-disabled"
			key := types.NamespacedName{Name: name, Namespace: testNamespace}

			d := testdata.NewDisabledPackageData(name, testNamespace, "for-kaniko-app")
			Expect(k8sClient.Create(ctx, packageFromData(d))).To(Succeed())
			DeferCleanup(func() {
				pkg := &environmentsv1.Package{}
				if err := k8sClient.Get(ctx, key, pkg); err == nil {
					_ = k8sClient.Delete(ctx, pkg)
					// The real reconciler's finalizer gate runs regardless of which
					// domain is injected — nothing else is watching this cluster
					// during these tests, so drive the delete path once more here
					// or the object is stuck in Terminating forever.
					_, _ = newPackageReconciler(&FakePackageDomain{}).Reconcile(ctx, reconcile.Request{NamespacedName: key})
				}
			})

			domain := &FakePackageDomain{}
			reconciler := newPackageReconciler(domain)

			// First reconcile on a brand-new object only adds the finalizer
			// and returns — the domain isn't invoked until the next pass.
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: key})

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: key,
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(domain.Called).To(BeTrue())

			pkgObj, ok := domain.Cmd.Obj.(*environmentsv1.Package)
			Expect(ok).To(BeTrue())

			var contract testdata.PackageContract
			Expect(json.Unmarshal(pkgObj.Spec.Contract.Raw, &contract)).To(Succeed())
			// Domain receives the disabled Package — suspension logic lives in domain
			Expect(contract.Enabled).To(BeFalse())
		})
	})

	// -------------------------------------------------------------------------
	// MAINTAINER AND METADATA
	// -------------------------------------------------------------------------

	Context("Package maintainer and metadata", func() {
		It("carries maintainer metadata through to the domain", func() {
			const name = "pkg-metadata"
			key := types.NamespacedName{Name: name, Namespace: testNamespace}

			d := testdata.NewPackageData(name, testNamespace, "for-kaniko-app")
			Expect(k8sClient.Create(ctx, packageFromData(d))).To(Succeed())
			DeferCleanup(func() {
				pkg := &environmentsv1.Package{}
				if err := k8sClient.Get(ctx, key, pkg); err == nil {
					_ = k8sClient.Delete(ctx, pkg)
					// The real reconciler's finalizer gate runs regardless of which
					// domain is injected — nothing else is watching this cluster
					// during these tests, so drive the delete path once more here
					// or the object is stuck in Terminating forever.
					_, _ = newPackageReconciler(&FakePackageDomain{}).Reconcile(ctx, reconcile.Request{NamespacedName: key})
				}
			})

			domain := &FakePackageDomain{}
			reconciler := newPackageReconciler(domain)

			// First reconcile on a brand-new object only adds the finalizer
			// and returns — the domain isn't invoked until the next pass.
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: key})

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: key,
			})

			Expect(err).NotTo(HaveOccurred())

			pkgObj, ok := domain.Cmd.Obj.(*environmentsv1.Package)
			Expect(ok).To(BeTrue())

			var contract testdata.PackageContract
			Expect(json.Unmarshal(pkgObj.Spec.Contract.Raw, &contract)).To(Succeed())
			Expect(contract.Maintainers).To(HaveLen(1))
			Expect(contract.Maintainers[0].Name).To(Equal("Neo"))
			Expect(contract.Maintainers[0].Email).To(Equal("neo@blanketops.online"))
			Expect(contract.Version).To(Equal("v1.2.3"))
		})
	})

	// -------------------------------------------------------------------------
	// NOT FOUND — CR deleted before reconcile loop runs
	// -------------------------------------------------------------------------

	Context("Package not found", func() {
		It("returns no error when the Package CR no longer exists", func() {
			domain := &FakePackageDomain{}
			reconciler := newPackageReconciler(domain)

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{
					Name:      missingName,
					Namespace: testNamespace,
				},
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(domain.Called).To(BeFalse())
		})
	})
})
