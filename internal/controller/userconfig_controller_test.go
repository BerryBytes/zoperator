/*
Copyright 2024.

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

package controller

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	myoperatorv1alpha1 "01cloud/zoperator/api/v1alpha1"

	sealedsecretsv1alpha1 "github.com/bitnami-labs/sealed-secrets/pkg/apis/sealedsecrets/v1alpha1"
)

// The manager started in suite_test.go reconciles the UserConfigs created here.
var _ = Describe("UserConfig Controller", func() {
	const timeout = time.Second * 15
	const interval = time.Millisecond * 250
	const encryptedPassword = "AgCCCQB6Isjzt/mdp3+n7C57RG0aBLwU/0b8DSYCIPJgPKn/il9C7ZPVD6r2GiD1u2GHYhva01wLNUnU+AnB6ZGL5oD1kiJM+FtGOMywsEySC/JTveOvDOPavwx5JGpd1vtTjPBnf2w7bSCwXyO0bGKLQOWjJsKWK/UQ9zeZ+TAa5TYWRkj9Je2sl2jA0uCt2vp1srY9AjvsQoTYYT6SZ27tLyzkCpZkwLCqOTtgq+kvb+jltmltnflx/7RNBX5+5a9JfrbT2tn24CASpANnqs9lxkrjcfhhfIAy9wM/ffmdaKc5PQjTRowcWu//nkRL2iTTJSd8rB8EssLcpxngywmWaFBJ9vnbMiQQ0F7seeSBTI+pGk4HhmTvRV2I8IYFXfZQWMr2bw9DXBAUoyaVHPM4EWfme90+iDmrkSYS6E9++sHTHxqIswoi04ngS0VYDiJ8YWSR9ulTPJ6A0jOJYsUI6sVRCwMDwa9k1/E3nk3SnIlzgXXwrP+kvAqBfMjvlFwdygFxlIz2NEyajqVLezsoyCDMxHNnYt2dIR1Ji1URznbYf2jvLDjhIt0WXJ6t7XJqUrJmL2wGm7gznPSlkp/iSTHFoFge4B5T4iZ+6uMUgjJYorCJpHmheBSKg3/i/ILm2EPv6VnQGgk434QwbbeGh+zh1LBN3XEKXq0TAjOmZU9rBFdGG6M1IIJzNEL4x472z61Gh6ut+xRC"

	var ctx context.Context
	var key types.NamespacedName
	var userconfig *myoperatorv1alpha1.UserConfig
	var count int

	BeforeEach(func() {
		ctx = context.Background()
		// envtest never finishes deleting namespaces, so every spec uses its own name.
		count++
		key = types.NamespacedName{Name: fmt.Sprintf("test-user-%d-%d", GinkgoRandomSeed(), count)}
		userconfig = &myoperatorv1alpha1.UserConfig{
			ObjectMeta: metav1.ObjectMeta{Name: key.Name},
			Spec: myoperatorv1alpha1.UserConfigSpec{
				Identity: myoperatorv1alpha1.Identity{
					Username: "test-user",
					Contact:  "test@gmail.com",
					Groups:   []string{"viewer"},
				},
				Permissions: myoperatorv1alpha1.Permissions{
					Resources: []myoperatorv1alpha1.ResourcePermission{
						{Resource: "pods", Operation: "R"},
					},
				},
				Secrets: []myoperatorv1alpha1.Secret{
					{
						Name: "test-sealed-secret",
						Type: "sealed",
						SealedSecret: &myoperatorv1alpha1.SealedSecret{
							EncryptedData: map[string]string{"password": encryptedPassword},
						},
					},
				},
			},
		}
	})

	Context("Creating a UserConfig", func() {
		BeforeEach(func() {
			Expect(k8sClient.Create(ctx, userconfig)).To(Succeed())
		})

		It("should successfully create the resource", func() {
			resource := &myoperatorv1alpha1.UserConfig{}
			Expect(k8sClient.Get(ctx, key, resource)).To(Succeed())
			Expect(resource.Spec).To(Equal(userconfig.Spec))
		})

		It("should create a namespace owned by the UserConfig", func() {
			namespace := &corev1.Namespace{}
			Eventually(func() error {
				return k8sClient.Get(ctx, key, namespace)
			}, timeout, interval).Should(Succeed())
			Expect(metav1.IsControlledBy(namespace, userconfig)).To(BeTrue())
		})

		It("should update the resource when UserConfig is updated", func() {
			// The controller writes to the object too, so retry on conflicts.
			Eventually(func() error {
				latest := &myoperatorv1alpha1.UserConfig{}
				if err := k8sClient.Get(ctx, key, latest); err != nil {
					return err
				}
				latest.Spec.Identity.Username = "updated-user"
				return k8sClient.Update(ctx, latest)
			}, timeout, interval).Should(Succeed())

			resource := &myoperatorv1alpha1.UserConfig{}
			Expect(k8sClient.Get(ctx, key, resource)).To(Succeed())
			Expect(resource.Spec.Identity.Username).To(Equal("updated-user"))
		})

		It("should delete the namespace when UserConfig is deleted", func() {
			Eventually(func(g Gomega) {
				latest := &myoperatorv1alpha1.UserConfig{}
				g.Expect(k8sClient.Get(ctx, key, latest)).To(Succeed())
				g.Expect(controllerutil.ContainsFinalizer(latest, userConfigFinalizer)).To(BeTrue())
				g.Expect(k8sClient.Get(ctx, key, &corev1.Namespace{})).To(Succeed())
			}, timeout, interval).Should(Succeed())

			Expect(k8sClient.Delete(ctx, userconfig)).To(Succeed())

			Eventually(func(g Gomega) {
				err := k8sClient.Get(ctx, key, &myoperatorv1alpha1.UserConfig{})
				g.Expect(errors.IsNotFound(err)).To(BeTrue())
				namespace := &corev1.Namespace{}
				if err := k8sClient.Get(ctx, key, namespace); !errors.IsNotFound(err) {
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(namespace.DeletionTimestamp.IsZero()).To(BeFalse())
				}
			}, timeout, interval).Should(Succeed())
		})

		It("should create a sealed-secret when UserConfig is created", func() {
			secret := &sealedsecretsv1alpha1.SealedSecret{}
			Eventually(func() error {
				return k8sClient.Get(ctx, types.NamespacedName{Name: "test-sealed-secret", Namespace: key.Name}, secret)
			}, timeout, interval).Should(Succeed())
			Expect(secret.Spec.EncryptedData).To(HaveKeyWithValue("password", encryptedPassword))
			Expect(metav1.IsControlledBy(secret, userconfig)).To(BeTrue())
		})
	})

	DescribeTable("Validating the contact address",
		func(contact string, valid bool) {
			userconfig.Spec.Identity.Contact = contact
			err := k8sClient.Create(ctx, userconfig)
			if valid {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(errors.IsInvalid(err)).To(BeTrue())
			}
		},
		Entry("accepts a plain address", "first.last@gmail.com", true),
		Entry("rejects a leading dot", ".first@gmail.com", false),
		Entry("rejects a trailing dot", "first.@gmail.com", false),
		Entry("rejects two dots in a row", "first..last@gmail.com", false),
		Entry("rejects other domains", "first@example.com", false),
	)
})
