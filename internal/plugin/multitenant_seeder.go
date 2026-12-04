package plugin

// Seeding an organization.
//
// `grit seed` made a platform administrator and four demo users and stopped,
// so a freshly generated tenant project had no organization in it. Every
// customer-facing screen then answered 400, because a tenant-scoped query
// refuses to run without a scope, and the first thing anybody did with a new
// project was meet that.
//
// The administrator is deliberately NOT put in the organization. An operator
// is not a customer, and seeding them as one teaches the opposite of what the
// separation is for. Jane owns it, which is also what makes her the account
// to sign in with on the customer side.

// mtOrganizationsSeeder returns internal/database/organizations_seeder.go.
func mtOrganizationsSeeder(module string) string {
	return `package database

import (
	"fmt"
	"log"
	"os"

	"gorm.io/gorm"

	"` + module + `/internal/models"
)

// SeedOrganizations puts the demo users in an organization so the customer
// side of a fresh project works.
//
// Without this, a tenant-scoped project seeds accounts that cannot read
// anything: every scoped query answers 400 until the caller belongs
// somewhere, which is correct and also means there is nothing to look at.
//
// The platform administrator is not a member, on purpose. admin@example.com
// operates the service and Jane is a customer of it, and the moment those two
// are the same account the distinction stops being visible in the one place
// it is easiest to learn.
//
// Development only, like the demo users it depends on.
func SeedOrganizations(db *gorm.DB) error {
	if !seedDevDefaults() {
		log.Printf("Skipping the demo organization: APP_ENV is %q, not development", os.Getenv("APP_ENV"))
		return nil
	}

	var owner models.User
	if err := db.Where("email = ?", "jane@example.com").First(&owner).Error; err != nil {
		// The demo users are seeded first and are themselves development
		// only. Nothing to attach an organization to is not a failure.
		log.Println("No demo users, so no demo organization")
		return nil
	}

	var count int64
	if err := db.Model(&models.Organization{}).Where("slug = ?", "demo").Count(&count).Error; err != nil {
		return fmt.Errorf("counting the demo organization: %w", err)
	}
	if count > 0 {
		log.Println("Demo organization already exists, skipping...")
		return nil
	}

	// Active is set explicitly: the column has no default, because a default
	// makes Active:false unstorable on create. See models.Organization.
	org := models.Organization{
		Name:        "Demo Organisation",
		Slug:        "demo",
		Description: "Seeded so the customer side of a new project has somewhere to be.",
		OwnerID:     owner.ID,
		Active:      true,
	}
	if err := db.Create(&org).Error; err != nil {
		return fmt.Errorf("creating the demo organization: %w", err)
	}

	// Owner first. The role lives on the membership, and "owner" is what the
	// member-management checks read; no platform role is granted here, which
	// is the whole point of grit#130.
	members := []models.OrganizationMember{
		{UserID: owner.ID, OrganizationID: org.ID, Role: "owner"},
	}
	for _, email := range []string{"robert@example.com", "emily@example.com"} {
		var user models.User
		if err := db.Where("email = ?", email).First(&user).Error; err != nil {
			continue
		}
		members = append(members, models.OrganizationMember{
			UserID:         user.ID,
			OrganizationID: org.ID,
			Role:           "member",
		})
	}
	for _, member := range members {
		if err := db.Create(&member).Error; err != nil {
			return fmt.Errorf("adding %s to the demo organization: %w", member.UserID, err)
		}
	}

	log.Printf("Created organization: %s with %d members", org.Name, len(members))
	log.Println("  Sign in on the customer side as jane@example.com / admin123")
	log.Println("  admin@example.com is the operator and is deliberately not a member")
	return nil
}
`
}
