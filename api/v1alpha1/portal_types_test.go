package v1alpha1_test

import (
	"testing"

	. "github.com/onsi/gomega"

	v1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
)

func TestIsCloudScalerEnabledDefaultsTrue(t *testing.T) {
	g := NewWithT(t)

	g.Expect((*v1alpha1.PortalFeatures)(nil).IsCloudScalerEnabled()).To(BeTrue())
	g.Expect((&v1alpha1.PortalFeatures{}).IsCloudScalerEnabled()).To(BeTrue())

	disabled := false
	g.Expect((&v1alpha1.PortalFeatures{CloudScaler: &disabled}).IsCloudScalerEnabled()).To(BeFalse())

	enabled := true
	g.Expect((&v1alpha1.PortalFeatures{CloudScaler: &enabled}).IsCloudScalerEnabled()).To(BeTrue())
}
