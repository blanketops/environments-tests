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
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	environmentsv1alpha1 "github.com/blanketops/environments-api/api/environments/v1alpha1"
	eventsv1alpha1 "github.com/blanketops/environments-api/api/events/v1alpha1"
	sourcesv1alpha1 "github.com/blanketops/environments-api/api/sources/v1alpha1"
	"github.com/blanketops/environments/core/engine"
	"github.com/blanketops/environments/core/registry"
	"github.com/go-logr/logr"
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var (
	ctx       context.Context
	cancel    context.CancelFunc
	cfg       *rest.Config
	k8sClient client.Client
	testEnv   *testEnvironment
)

type testEnvironment struct {
	mgr      ctrl.Manager
	registry *registry.Registry
	eng      *engine.Engine
	scheme   *runtime.Scheme
}

func newTestEnvironment() (*testEnvironment, error) {
	// Use a local manager with the test scheme
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme.Scheme,
	})
	if err != nil {
		return nil, err
	}

	// Create registry and engine for fake domains
	reg := registry.NewRegistry()
	eng := engine.NewEngine(reg, logr.Discard())

	// Register fake domains
	reg.RegisterDomain(environmentsv1alpha1.GroupVersion.WithKind("Build"), &FakeBuildDomain{})
	reg.RegisterDomain(environmentsv1alpha1.GroupVersion.WithKind("Deployment"), &FakeDeploymentDomain{})
	reg.RegisterDomain(environmentsv1alpha1.GroupVersion.WithKind("Environment"), &FakeEnvironmentDomain{})
	reg.RegisterDomain(environmentsv1alpha1.GroupVersion.WithKind("Package"), &FakePackageDomain{})
	reg.RegisterDomain(environmentsv1alpha1.GroupVersion.WithKind("ServiceUnit"), &FakeServiceUnitDomain{})

	return &testEnvironment{
		mgr:      mgr,
		registry: reg,
		eng:      eng,
		scheme:   mgr.GetScheme(),
	}, nil
}

func (e *testEnvironment) Start(ctx context.Context) error {
	return e.mgr.Start(ctx)
}

func (e *testEnvironment) GetClient() client.Client {
	return e.mgr.GetClient()
}

func (e *testEnvironment) GetEngine() *engine.Engine {
	return e.eng
}

func (e *testEnvironment) GetRegistry() *registry.Registry {
	return e.registry
}

func TestControllers(t *testing.T) {
	RegisterFailHandler(Fail)

	RunSpecs(t, "Controller Suite")
}

// This suite runs against envtest with fake domains registered.
// It does not use the real controller-manager — fake domains are registered
// directly with the engine to test controller logic in isolation.
var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	ctx, cancel = context.WithCancel(context.TODO())

	var err error
	err = environmentsv1alpha1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())

	Expect(sourcesv1alpha1.AddToScheme(scheme.Scheme)).To(Succeed())
	Expect(eventsv1alpha1.AddToScheme(scheme.Scheme)).To(Succeed())

	By("setting up test environment with fake domains")
	cfg, err = config.GetConfig()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	testEnv, err = newTestEnvironment()
	Expect(err).NotTo(HaveOccurred())

	// Start the manager in background
	go func() {
		_ = testEnv.Start(ctx)
	}()

	// Wait for cache sync
	Expect(testEnv.mgr.GetCache().WaitForCacheSync(ctx)).To(BeTrue())
})

var _ = AfterSuite(func() {
	if cancel != nil {
		cancel()
	}
})
