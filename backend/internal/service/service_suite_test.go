package service_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/crypto/bcrypt"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
)

func TestService(t *testing.T) {
	RegisterFailHandler(Fail)
	auth.BcryptCost = bcrypt.MinCost // hashing speed is not under test here
	RunSpecs(t, "Service Suite")
}
