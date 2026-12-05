package plugin

import "strings"

// mtMiddleware emits the middleware that resolves the active organization.
func mtMiddleware(ctx Context) string {
	src := `package middleware

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/authz"
	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/tenant"
)

// The browser is told it may send the header this middleware reads.
//
// Without it the preflight succeeds and the real request is never sent: no
// status, no log line, an axios network error with nothing behind it. It only
// shows up once a user has a second organization, because until then the API
// picks the single one without being told (grit#107).
//
// Registered from here rather than edited into cors.go, so it arrives with this
// file and goes away when grit plugin remove multitenant deletes it.
func init() { AllowRequestHeader("X-Organization-ID") }

// lastUsedDebounce is how stale the last-used stamp may get before a request
// refreshes it. Writing on every request would turn every read into a read and
// a write. A minute is far below the rate anybody switches organizations at,
// and far above the rate one page's parallel requests arrive at.
const lastUsedDebounce = time.Minute

// Tenant resolves the caller's active organization and puts it on the request
// context, where the GORM scoping callbacks pick it up.
//
// Resolution order:
//  1. the X-Organization-ID header (explicit; what SPA clients send)
//  2. the user's only organization, if they belong to exactly one
//  3. the one they were working in most recently
//
// Step 3 is why a client no longer has to remember anything. Without it a
// member of several organizations who named none resolved to no organization,
// so every client held a choice in browser storage and sent it on every
// request. That stored choice is what went stale, and a stale one answered 404
// to everything the app did, /auth/me included.
//
// No subdomain resolution: it forces DNS and TLS decisions on every deployment
// and makes local development awkward.
//
// Membership is ALWAYS verified against the database. Trusting the header alone
// would let any authenticated user read another tenant's data by editing one
// request header — the whole isolation model rests on this check.
func Tenant(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := c.Get("user_id")
		if !ok {
			c.Next() // unauthenticated; nothing to scope
			return
		}
		uid, _ := userID.(string)

		requested := c.GetHeader("X-Organization-ID")
		// Organization control routes are how a client recovers from a stale
		// saved choice. Resolve those from their route id (when present), not
		// from the old header; otherwise a revoked membership would also block
		// listing organizations and accepting a fresh invitation.
		fullPath := c.FullPath()
		// Whether the id being checked is the client's saved choice or a
		// record it named in the route. The two failures look identical to a
		// client and mean opposite things, so they answer with different
		// codes below.
		fromHeader := true
		if strings.Contains(fullPath, "/organizations") {
			requested = c.Param("id")
			fromHeader = false
			if strings.HasSuffix(fullPath, "/restore") {
				requested = ""
			}
		}
		// Who you are is not organization-scoped. /auth/me is the probe every
		// route guard in every client makes, and letting a saved organization
		// decide whether it answers meant one stale id reported the reader as
		// signed out everywhere at once.
		if strings.Contains(fullPath, "/organization-invitations/accept") ||
			strings.Contains(fullPath, "/auth/verify-email") ||
			strings.Contains(fullPath, "/auth/me") {
			requested = ""
		}

		var memberships []models.OrganizationMember
		if err := tenant.Unscoped(db).Model(&models.OrganizationMember{}).
			Joins("JOIN organizations ON organizations.id = organization_members.organization_id").
			Where("organization_members.user_id = ? AND organizations.active = ?", uid, true).
			Find(&memberships).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not resolve organization"},
			})
			c.Abort()
			return
		}

		active := ""
		switch {
		case requested != "":
			for _, m := range memberships {
				if m.OrganizationID == requested {
					active = requested
					break
				}
			}
			if active == "" {
				// Asked for an organization they do not belong to. 404 rather
				// than 403: a 403 confirms it exists and lets an attacker
				// enumerate tenant ids.
				//
				// A distinct code when the id arrived in the header, because
				// that is not a missing record, it is a client holding a
				// saved choice that has gone stale: an organization deleted,
				// a membership revoked, or another project that used this
				// browser origin before. The client could not tell those
				// apart from an ordinary 404, so it kept sending the dead id
				// and every request it made answered 404, /auth/me included.
				// That bricked the whole app until somebody cleared the
				// browser's storage by hand. The client clears it now, on
				// this code.
				code := "NOT_FOUND"
				if fromHeader {
					code = "ORGANIZATION_SCOPE_STALE"
				}
				c.JSON(http.StatusNotFound, gin.H{
					"error": gin.H{"code": code, "message": "Organization not found"},
				})
				c.Abort()
				return
			}
		case len(memberships) == 1:
			active = memberships[0].OrganizationID
		case len(memberships) > 1:
			active = lastUsedOrganization(memberships)
		}

		if active != "" {
			c.Set("org_id", active)
			roleID := roleFor(memberships, active)
			c.Set("org_role_id", roleID)
			addOrgGrants(c, db, roleID)
			for _, membership := range memberships {
				if membership.OrganizationID == active && membership.Role == "admin" {
					addGrant(c, "orgmembers.manage")
					addGrant(c, "orgroles.manage")
					break
				}
			}
			c.Request = c.Request.WithContext(tenant.WithOrg(c.Request.Context(), active))
			// fromHeader, not "resolved an organization", is the right signal
			// for what counts as working in one. An id taken from a route
			// such as /organizations/:id means somebody opened that
			// organization's settings, which should not silently move where
			// their next unnamed request lands.
			stampLastUsed(db, uid, active, memberships, fromHeader)
		}
		c.Next()
	}
}

// lastUsedOrganization picks the organization this person was working in most
// recently.
//
// Deterministic when nothing has been stamped yet: the oldest membership wins,
// rather than whichever row the database happened to return first. A fallback
// that varies between two identical requests is worse than a wrong one,
// because it looks like the data moved.
func lastUsedOrganization(memberships []models.OrganizationMember) string {
	best := memberships[0]
	for _, candidate := range memberships[1:] {
		if moreRecentlyUsed(candidate, best) {
			best = candidate
		}
	}
	return best.OrganizationID
}

// moreRecentlyUsed reports whether candidate should win over best. Never used
// loses to ever used, and two never-used memberships fall back to the older.
func moreRecentlyUsed(candidate, best models.OrganizationMember) bool {
	if candidate.LastUsedAt == nil && best.LastUsedAt == nil {
		return candidate.CreatedAt.Before(best.CreatedAt)
	}
	if candidate.LastUsedAt == nil {
		return false
	}
	if best.LastUsedAt == nil {
		return true
	}
	return candidate.LastUsedAt.After(*best.LastUsedAt)
}

// stampLastUsed records which organization this request was for, so the next
// request that names none lands in the same place.
//
// Only a deliberate choice is written. Resolving by fallback must not write at
// all: an id taken from a route such as /organizations/:id scopes the request
// it arrived on and nothing after it, so recording it would make reading one
// organization's settings silently switch the next unnamed request to it.
//
// Nor is there anything to gain. A member of one organization resolves to it
// without a stamp, and a member of several who has never chosen resolves to the
// same one every time, so the only thing a stamp can add is a choice somebody
// actually made.
//
// Best effort by design: losing this write costs the next unnamed request a
// fallback to a different organization, not correctness. The scoping itself
// comes from the membership check above, which has already passed.
func stampLastUsed(db *gorm.DB, userID, orgID string, memberships []models.OrganizationMember, explicit bool) {
	if !explicit {
		return
	}
	for _, membership := range memberships {
		if membership.OrganizationID != orgID {
			continue
		}
		if membership.LastUsedAt != nil && time.Since(*membership.LastUsedAt) < lastUsedDebounce {
			return
		}
		now := time.Now()
		if err := tenant.Unscoped(db).Model(&models.OrganizationMember{}).
			Where("user_id = ? AND organization_id = ?", userID, orgID).
			Update("last_used_at", &now).Error; err != nil {
			log.Printf("tenant: could not record the active organization for user %s: %v", userID, err)
		}
		return
	}
}

// addOrgGrants gives the caller the permissions their role in THIS organization
// carries, for this request only.
//
// A per-organization role adds to the platform ones rather than replacing them:
// an organization cannot take away a permission the platform granted, and an
// existing project that has no membership roles behaves exactly as before. Until
// this existed the membership role was stored, put on the context, and read by
// nothing, so being an administrator of one organization meant being one
// everywhere.
func addOrgGrants(c *gin.Context, db *gorm.DB, roleID string) {
	if roleID == "" {
		return
	}
	extra, err := authz.GrantsForRole(db, roleID)
	if err != nil || len(extra) == 0 {
		// Not fatal: the request continues with the platform grants, which fails
		// closed rather than 500ing every route because one role row is bad.
		return
	}
	existing, _ := c.Get("user_grants")
	list, _ := existing.([]string)

	seen := make(map[string]bool, len(list)+len(extra))
	merged := make([]string, 0, len(list)+len(extra))
	for _, grant := range append(append([]string{}, list...), extra...) {
		if seen[grant] {
			continue
		}
		seen[grant] = true
		merged = append(merged, grant)
	}
	c.Set("user_grants", merged)
}

func addGrant(c *gin.Context, grant string) {
	existing, _ := c.Get("user_grants")
	list, _ := existing.([]string)
	for _, current := range list { if current == grant { return } }
	c.Set("user_grants", append(list, grant))
}

func roleFor(memberships []models.OrganizationMember, orgID string) string {
	for _, m := range memberships {
		if m.OrganizationID == orgID {
			return m.RoleID
		}
	}
	return ""
}

// RequireOrganization rejects a request with no active organization. Put it on
// routes that operate on tenant data.
func RequireOrganization() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := c.Get("org_id"); !ok {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{
					"code":    "NO_ORGANIZATION",
					"message": "No organization is active: this account is a member of none",
				},
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
`
	return strings.ReplaceAll(strings.ReplaceAll(src, "~", "`"), "{{MODULE}}", ctx.Module)
}

// mtHandler emits the organization + membership API.
func mtHandler(ctx Context) string {
	src := `package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/authz"
	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/respond"
	"{{MODULE}}/internal/services"
	"{{MODULE}}/internal/storage"
	"{{MODULE}}/internal/tenant"
)

// OrganizationHandler serves organization + membership endpoints.
// OrganizationHooks is what the application wants to happen around the
// organization lifecycle, without editing this file.
//
// The problem they solve: every real product has something that must happen
// when an organization is created (a default workspace, a welcome email, a
// row in another system) or when somebody joins or leaves. Without a hook the
// only way in is to edit the handler, and an edited handler is one grit
// upgrade cannot maintain for you.
//
// Each runs INSIDE the same transaction as the write it belongs to, so a hook
// that returns an error rolls the whole thing back and nothing half-happened.
// That is the point: a default workspace that failed to save must not leave
// an organization that claims to have one.
//
// Set them in routes.go, beside the handler:
//
//	orgHandler.Hooks.AfterCreate = func(ctx context.Context, tx *gorm.DB, org *models.Organization) error {
//	    return tx.Create(&models.Workspace{OrgID: org.ID, Name: "General"}).Error
//	}
//
// A nil hook is not called. Adding a field here is not a breaking change.
type OrganizationHooks struct {
	// BeforeCreate runs with the organization filled in and not yet written.
	// Change it, or refuse it by returning an error.
	BeforeCreate func(ctx context.Context, tx *gorm.DB, org *models.Organization) error
	// AfterCreate runs once the organization and its owner's membership are
	// both written, in the same transaction.
	AfterCreate func(ctx context.Context, tx *gorm.DB, org *models.Organization) error
	// AfterMemberAdded runs when somebody joins, however they joined: added
	// by an admin, or by accepting an invitation.
	AfterMemberAdded func(ctx context.Context, tx *gorm.DB, orgID, userID, role string) error
	// AfterMemberRemoved runs when somebody is removed or leaves.
	AfterMemberRemoved func(ctx context.Context, tx *gorm.DB, orgID, userID string) error
}

type OrganizationHandler struct {
	DB      *gorm.DB
	Storage *storage.Storage
	// Hooks are the application's, set in routes.go. See OrganizationHooks.
	Hooks OrganizationHooks
}

func NewOrganizationHandler(db *gorm.DB, storageService *storage.Storage) *OrganizationHandler {
	return &OrganizationHandler{DB: db, Storage: storageService}
}

func (h *OrganizationHandler) roles() *services.RoleService {
	return &services.RoleService{DB: h.DB}
}

// MyOrganizations lists the organizations the caller belongs to.
//
// Reads memberships first and looks organizations up by id, rather than listing
// organizations and filtering — so a bug here can only ever return too FEW
// rows, never another tenant's.
func (h *OrganizationHandler) MyOrganizations(c *gin.Context) {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)

	var memberships []models.OrganizationMember
	if err := tenant.Unscoped(h.DB).Model(&models.OrganizationMember{}).
		Joins("JOIN organizations ON organizations.id = organization_members.organization_id").
		Where("organization_members.user_id = ? AND organizations.active = ?", uid, true).
		Find(&memberships).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load organizations"}})
		return
	}
	if len(memberships) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []models.Organization{}})
		return
	}

	ids := make([]string, 0, len(memberships))
	for _, m := range memberships {
		ids = append(ids, m.OrganizationID)
	}

	// Organizations are not themselves tenant-scoped rows, so this lookup is
	// exempt from the scoping callbacks.
	var orgs []models.Organization
	if err := tenant.Unscoped(h.DB).Where("id IN ?", ids).Find(&orgs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load organizations"}})
		return
	}

	active, _ := c.Get("org_id")
	c.JSON(http.StatusOK, gin.H{"data": orgs, "active": active})
}

// MyArchivedOrganizations lets an owner restore an organization without
// exposing archived tenant data to other former members.
func (h *OrganizationHandler) MyArchivedOrganizations(c *gin.Context) {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	var orgs []models.Organization
	if err := tenant.Unscoped(h.DB).Where("owner_id = ? AND active = ?", uid, false).Order("updated_at desc").Find(&orgs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not load archived organizations"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data":orgs})
}

type createOrgInput struct {
	Name        string ~json:"name" binding:"required"~
	Description string ~json:"description"~
}

// Create makes an organization and adds the caller as its owner.
func (h *OrganizationHandler) Create(c *gin.Context) {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)

	var in createOrgInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Name is required"}})
		return
	}

	org := models.Organization{
		Name:        strings.TrimSpace(in.Name),
		Slug:        h.availableSlug(slugify(in.Name), ""),
		Description: in.Description,
		OwnerID:     uid,
		OwnerLabel:  "Owner",
		AdminLabel:  "Admin",
		MemberLabel: "Member",
		Active:      true,
	}

	// Both writes in one transaction: an organization with no members is
	// unreachable, because every read goes through membership.
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if h.Hooks.BeforeCreate != nil {
			if err := h.Hooks.BeforeCreate(c.Request.Context(), tx, &org); err != nil {
				return err
			}
		}
		if err := tenant.Unscoped(tx).Create(&org).Error; err != nil {
			return err
		}
		// No role. The creator is the organization's owner, which is what
		// canManageMembers reads, and that is the whole of what they need.
		//
		// This used to assign the PLATFORM ADMIN role, whose grants
		// addOrgGrants then merged into every request made with the
		// organization active. ADMIN holds "*", so anybody who created an
		// organization could read every user on the platform rather than
		// their own members: 403 before, 200 and the whole table after. That
		// is what GHSA-4j45-98gm-mv9v describes about a membership role
		// holding a platform grant, and the plugin was doing it by default.
		// See grit#130.
		if err := tenant.Unscoped(tx).Create(&models.OrganizationMember{
			UserID:         uid,
			OrganizationID: org.ID,
			Role:           "owner",
		}).Error; err != nil {
			return err
		}
		// After both writes and still inside the transaction: whatever the
		// application sets up here either lands with the organization or
		// takes it down with it.
		if h.Hooks.AfterCreate != nil {
			if err := h.Hooks.AfterCreate(c.Request.Context(), tx, &org); err != nil {
				return err
			}
		}
		if h.Hooks.AfterMemberAdded != nil {
			return h.Hooks.AfterMemberAdded(c.Request.Context(), tx, org.ID, uid, "owner")
		}
		return nil
	})
	if err != nil {
		// availableSlug picked a free one, and a concurrent create took it
		// between the look and the insert. The unique index is the truth and
		// the check is a courtesy, so a violation has to answer what the
		// check would have (grit#199, item 3). Before this it was a 500,
		// which tells the person filling the form nothing they can act on.
		if _, dup := respond.DuplicateKey(c, err); dup {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "SLUG_TAKEN", "message": "That slug was taken while you were creating this organization. Try again."}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not create organization"}})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": org, "message": "Organization created"})
}

// Get returns one organization's profile to any member of it.
func (h *OrganizationHandler) Get(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isMember(c, orgID) {
		return
	}
	var org models.Organization
	if err := tenant.Unscoped(h.DB).Where("id = ?", orgID).First(&org).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Organization not found"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": org})
}

var organizationSlugPattern = regexp.MustCompile("^[a-z0-9]+(?:-[a-z0-9]+)*$")

func normalizeSlug(raw string) string {
	return strings.Trim(strings.ToLower(strings.TrimSpace(raw)), "-")
}

func validateSlug(slug string) string {
	if slug == "" {
		return "A slug is required"
	}
	if len(slug) > 160 {
		return "The slug must be 160 characters or fewer"
	}
	if !organizationSlugPattern.MatchString(slug) {
		return "The slug may contain lowercase letters, digits and single hyphens"
	}
	return ""
}

// availableSlug returns a free slug, starting from base and adding -2, -3 and
// so on. Creating two organizations called "Acme" used to fail on the unique
// index instead of naming the second one.
func (h *OrganizationHandler) availableSlug(base, excludeID string) string {
	base = normalizeSlug(base)
	if base == "" {
		base = "org"
	}
	if len(base) > 150 {
		base = strings.Trim(base[:150], "-")
	}
	candidate := base
	for i := 2; i < 1000; i++ {
		query := tenant.Unscoped(h.DB).Model(&models.Organization{}).Where("slug = ?", candidate)
		if excludeID != "" {
			query = query.Where("id <> ?", excludeID)
		}
		var count int64
		if err := query.Count(&count).Error; err != nil {
			return candidate
		}
		if count == 0 {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano())
}

// SlugAvailable is the form's live check. It answers 200 either way: the slug
// "taken" is a normal answer to "is this one free", not an error.
func (h *OrganizationHandler) SlugAvailable(c *gin.Context) {
	slug := normalizeSlug(c.Query("slug"))
	if reason := validateSlug(slug); reason != "" {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"slug": slug, "available": false, "reason": reason}})
		return
	}
	query := tenant.Unscoped(h.DB).Model(&models.Organization{}).Where("slug = ?", slug)
	if exclude := strings.TrimSpace(c.Query("exclude")); exclude != "" {
		query = query.Where("id <> ?", exclude)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check the slug"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"slug": slug, "available": count == 0}})
}

type organizationProfileInput struct {
	Name        string ~json:"name" binding:"required"~
	Slug        string ~json:"slug"~
	Description string ~json:"description"~
	Website     string ~json:"website"~
	LegalName   string ~json:"legal_name"~
	TaxID       string ~json:"tax_id"~
	TaxCountry  string ~json:"tax_country"~
	AddressLine1 string ~json:"address_line1"~
	AddressLine2 string ~json:"address_line2"~
	City        string ~json:"city"~
	Region      string ~json:"region"~
	PostalCode  string ~json:"postal_code"~
	Country     string ~json:"country"~
}

func normalizeISO2(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func validISO2(value string) bool {
	if value == "" {
		return true
	}
	if len(value) != 2 {
		return false
	}
	for _, r := range value {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// Update replaces the organization's profile.
//
// Owner or platform administrator only: these are the fields that identify the
// tenant, and a member manager's job is who belongs, not what the company is
// called. The logo is not here; it has its own upload endpoint and URL.
func (h *OrganizationHandler) Update(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) && !authz.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": "Only the organization owner may change its details"}})
		return
	}
	var in organizationProfileInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "A name is required"}})
		return
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 160 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "The name must contain 1 to 160 characters"}})
		return
	}
	slug := normalizeSlug(in.Slug)
	if reason := validateSlug(slug); reason != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": reason}})
		return
	}
	var conflict models.Organization
	err := tenant.Unscoped(h.DB).Where("slug = ? AND id <> ?", slug, orgID).First(&conflict).Error
	switch {
	case err == nil:
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "SLUG_TAKEN", "message": "That slug is already in use"}})
		return
	case !errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check the slug"}})
		return
	}

	website := strings.TrimSpace(in.Website)
	if website != "" {
		parsed, perr := url.Parse(website)
		if perr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "The website must be an http or https URL"}})
			return
		}
	}

	taxCountry := normalizeISO2(in.TaxCountry)
	country := normalizeISO2(in.Country)
	if !validISO2(taxCountry) || !validISO2(country) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Countries must be two-letter ISO codes"}})
		return
	}

	taxID := strings.ToUpper(strings.TrimSpace(in.TaxID))
	var taxIDValue *string
	if taxID != "" {
		if len(taxID) > 64 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "The tax id must be 64 characters or fewer"}})
			return
		}
		taxIDValue = &taxID
		var existing models.Organization
		err := tenant.Unscoped(h.DB).Where("tax_id = ? AND id <> ?", taxID, orgID).First(&existing).Error
		switch {
		case err == nil:
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "TAX_ID_TAKEN", "message": "That tax id already belongs to another organization"}})
			return
		case !errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check the tax id"}})
			return
		}
	}

	description := strings.TrimSpace(in.Description)
	if len([]rune(description)) > 500 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "The description must be 500 characters or fewer"}})
		return
	}
	if len([]rune(strings.TrimSpace(in.PostalCode))) > 32 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "The postal code must be 32 characters or fewer"}})
		return
	}

	update := models.Organization{
		Name:         name,
		Slug:         slug,
		Description:  description,
		Website:      website,
		LegalName:    strings.TrimSpace(in.LegalName),
		TaxID:        taxIDValue,
		TaxCountry:   taxCountry,
		AddressLine1: strings.TrimSpace(in.AddressLine1),
		AddressLine2: strings.TrimSpace(in.AddressLine2),
		City:         strings.TrimSpace(in.City),
		Region:       strings.TrimSpace(in.Region),
		PostalCode:   strings.TrimSpace(in.PostalCode),
		Country:      country,
	}
	// A struct update with Select, so cleared fields are written and the
	// BeforeUpdate version bump keeps working (a map dest cannot carry it).
	if err := tenant.Unscoped(h.DB).Model(&models.Organization{}).
		Select("name", "slug", "description", "website", "legal_name", "tax_id", "tax_country", "address_line1", "address_line2", "city", "region", "postal_code", "country").
		Where("id = ? AND active = ?", orgID, true).
		Updates(update).Error; err != nil {
		// Both SELECTs above can be overtaken between the look and the write.
		// The column the driver names decides which answer this is; when it
		// names none, the slug is the one a form is far likelier to be
		// fighting over (grit#199, item 3).
		if column, dup := respond.DuplicateKey(c, err); dup {
			code, message := "SLUG_TAKEN", "That slug is already in use"
			if column == "tax_id" {
				code, message = "TAX_ID_TAKEN", "That tax id already belongs to another organization"
			}
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": code, "message": message}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not update organization"}})
		return
	}

	var org models.Organization
	if err := tenant.Unscoped(h.DB).Where("id = ?", orgID).First(&org).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load organization"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": org, "message": "Organization updated"})
}

// The logo is stored by the project's configured storage driver, the same one
// every upload uses, so a local disk in development and a bucket in production
// both work without the plugin knowing which.
const organizationLogoMax = 2 << 20

func (h *OrganizationHandler) UploadLogo(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) && !authz.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": "Only the organization owner may change its logo"}})
		return
	}
	if h.Storage == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "STORAGE_UNAVAILABLE", "message": "File storage is not configured"}})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, organizationLogoMax)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_FILE", "message": "No image was provided"}})
		return
	}
	defer file.Close()
	if header.Size > organizationLogoMax {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "FILE_TOO_LARGE", "message": "The logo must be 2 MB or smaller"}})
		return
	}
	// Sniffed, not trusted: the declared type is whatever the client typed.
	mimeType, err := storage.DetectContentType(file, header.Header.Get("Content-Type"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_FILE_TYPE", "message": "That file is not an accepted image"}})
		return
	}
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_FILE_TYPE", "message": "The logo must be a PNG, JPEG, WebP or GIF image"}})
		return
	}

	// Under uploads/, which is the storage package's public prefix: a logo is
	// linked directly from pages, and a key outside it is served only through
	// a signed temporary URL, so the browser would have got a 404.
	key := storage.NewKey("uploads/organizations/"+orgID+"/logo", storage.Extension(header.Filename, mimeType))
	if err := h.Storage.Upload(c.Request.Context(), key, file, mimeType); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "UPLOAD_FAILED", "message": "Could not store the logo"}})
		return
	}
	logoURL := h.Storage.GetURL(key)
	// The one this replaces, read before the column moves on.
	previous := h.previousLogoKey(orgID)
	update := models.Organization{LogoURL: logoURL}
	if err := tenant.Unscoped(h.DB).Model(&models.Organization{}).
		Select("logo_url").Where("id = ?", orgID).Updates(update).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not save the logo"}})
		return
	}
	// After the column, never before: an object deleted ahead of a write that
	// then fails leaves the organization pointing at nothing.
	h.dropLogoObject(c, previous, key)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"logo_url": logoURL}, "message": "Logo updated"})
}

// RemoveLogo clears the reference and deletes the object behind it.
//
// It used to leave the object, on the reasoning that the storage driver owned
// its own cleanup. Nothing did: the orphan sweep reads the uploads TABLE for
// rows nothing claimed, and a logo is uploaded straight to storage and never
// gets a row, so every replaced or removed logo stayed in the bucket for ever
// (grit#199, item 2).
func (h *OrganizationHandler) RemoveLogo(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) && !authz.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": "Only the organization owner may change its logo"}})
		return
	}
	previous := h.previousLogoKey(orgID)
	update := models.Organization{LogoURL: ""}
	if err := tenant.Unscoped(h.DB).Model(&models.Organization{}).
		Select("logo_url").Where("id = ?", orgID).Updates(update).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not remove the logo"}})
		return
	}
	h.dropLogoObject(c, previous, "")
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"logo_url": ""}, "message": "Logo removed"})
}

// previousLogoKey is the storage key behind this organization's current logo,
// or "" when it cannot be established.
//
// Derived from the stored URL and then VERIFIED: the candidate is rendered
// back through the same GetURL that wrote the column, and only a byte-for-byte
// match is ever handed to a delete. A project that has moved its storage, or a
// driver whose URLs are not a base plus the key, declines rather than guesses,
// which leaves the object exactly where the old behaviour left it.
//
// The alternative was storing the key in a column of its own. This needs no
// migration and is exact where it answers at all, which for every logo this
// handler has written is always.
func (h *OrganizationHandler) previousLogoKey(orgID string) string {
	if h.Storage == nil {
		return ""
	}
	var current models.Organization
	if err := tenant.Unscoped(h.DB).Select("logo_url").
		Where("id = ?", orgID).First(&current).Error; err != nil {
		return ""
	}
	if current.LogoURL == "" {
		return ""
	}
	// Every key this handler writes starts here, so the key is the tail of
	// the URL from that marker on.
	marker := "uploads/organizations/" + orgID + "/"
	at := strings.Index(current.LogoURL, marker)
	if at < 0 {
		return ""
	}
	key := current.LogoURL[at:]
	if cut := strings.IndexAny(key, "?#"); cut >= 0 {
		key = key[:cut]
	}
	if h.Storage.GetURL(key) != current.LogoURL {
		return ""
	}
	return key
}

// dropLogoObject deletes a superseded logo, best effort.
//
// Best effort because the column has already moved: a bucket that refuses the
// delete is a leaked object, and failing the request over it would tell the
// operator their logo did not change when it did. keep is the key just
// written, so replacing a logo with itself does not delete it.
func (h *OrganizationHandler) dropLogoObject(c *gin.Context, key, keep string) {
	if h.Storage == nil || key == "" || key == keep {
		return
	}
	if err := h.Storage.Delete(c.Request.Context(), key); err != nil {
		log.Printf("organization logo: could not delete the superseded object %s: %v", key, err)
	}
}

// Members lists an organization's members. Callers must belong to it.
// memberSortColumns is what a client may order by, by name.
//
// A map rather than the string from the query, because the value goes into
// ORDER BY as text. Anything not in here is ignored and the default applies.
var memberSortColumns = map[string]string{
	"created_at": "organization_members.created_at",
	"email":      "users.email",
	"name":       "users.first_name",
	"role":       "role",
}

// Members lists an organization's people, a page at a time.
//
// It used to return every row. That is fine for the five-person organization
// everybody tests with and wrong for the thousand-person one: the whole table
// over the wire, into a page that renders all of it. The default page is 100,
// which is what the screens show, so nothing that worked before changed shape.
//
// q searches the name and the email. sort takes created_at, email, name or
// role, and order takes asc or desc.
func (h *OrganizationHandler) Members(c *gin.Context) {
	if !h.isMember(c, c.Param("id")) {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "100"))
	if pageSize < 1 {
		pageSize = 100
	}
	// A ceiling rather than an error: a client asking for ten thousand gets
	// two hundred and a meta block that says there are more.
	if pageSize > 200 {
		pageSize = 200
	}

	var members []struct {
		UserID    string    ~gorm:"column:user_id" json:"user_id"~
		Email     string    ~gorm:"column:email" json:"email"~
		FirstName string    ~gorm:"column:first_name" json:"first_name"~
		LastName  string    ~gorm:"column:last_name" json:"last_name"~
		Role      string    ~gorm:"column:role" json:"role"~
		RoleID    string    ~gorm:"column:role_id" json:"role_id,omitempty"~
		CreatedAt time.Time ~gorm:"column:created_at" json:"created_at"~
	}
	query := tenant.Unscoped(h.DB).Table("organization_members").
		Joins("JOIN users ON users.id = organization_members.user_id").
		Joins("JOIN organizations ON organizations.id = organization_members.organization_id").
		Where("organization_members.organization_id = ?", c.Param("id"))

	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		query = query.Where(
			"LOWER(users.email) LIKE ? OR LOWER(users.first_name) LIKE ? OR LOWER(users.last_name) LIKE ?",
			like, like, like)
	}

	// Counted before the page is taken, and on the same conditions, so the
	// total answers "how many match" rather than "how many came back".
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load members"}})
		return
	}

	order := "organization_members.created_at"
	if column, ok := memberSortColumns[c.Query("sort")]; ok {
		order = column
	}
	if strings.EqualFold(c.Query("order"), "asc") {
		order += " ASC"
	} else {
		order += " DESC"
	}

	if err := query.
		Select("organization_members.user_id, users.email, users.first_name, users.last_name, CASE WHEN organizations.owner_id = organization_members.user_id THEN 'owner' WHEN organization_members.role = '' THEN 'member' ELSE organization_members.role END AS role, organization_members.role_id, organization_members.created_at").
		Order(order).
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&members).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load members"}})
		return
	}

	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	c.JSON(http.StatusOK, gin.H{"data": members, "meta": gin.H{
		"total": total, "page": page, "page_size": pageSize, "pages": pages,
	}})
}

type addMemberInput struct {
	UserID string ~json:"user_id" binding:"required"~
	RoleID string ~json:"role_id"~
	Role string ~json:"role"~
}

// AddMember adds a user to an organization with a role.
func (h *OrganizationHandler) AddMember(c *gin.Context) {
	orgID := c.Param("id")
	if !h.canManageMembers(c, orgID) {
		return
	}

	var in addMemberInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "user_id is required"}})
		return
	}

	// Nobody hands out more than they hold. This is the guard that closes the
	// escalation even where the one above is relaxed, so it is checked on the
	// role itself rather than on who is asking.
	if why := h.roleBeyondCaller(c, orgID, in.RoleID); why != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": why}})
		return
	}

	memberRole := strings.ToLower(strings.TrimSpace(in.Role))
	if memberRole == "" { memberRole = "member" }
	if memberRole != "member" && memberRole != "admin" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code":"VALIDATION_ERROR", "message":"Role must be member or admin"}})
		return
	}
	if memberRole == "admin" && !h.isOwner(c, orgID) && !authz.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code":"FORBIDDEN", "message":"Only the organization owner may assign the admin role"}})
		return
	}
	member := models.OrganizationMember{UserID: in.UserID, OrganizationID: orgID, RoleID: in.RoleID, Role: memberRole}
	// Upsert: re-adding an existing member updates their role rather than
	// failing on the composite primary key. An explicit update, not Save:
	// Save writes every column, so the zero CreatedAt in this struct replaced
	// the row's original join date with 0001-01-01.
	var existing models.OrganizationMember
	err := tenant.Unscoped(h.DB).Where("user_id = ? AND organization_id = ?", in.UserID, orgID).First(&existing).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		if err := tenant.Unscoped(h.DB).Create(&member).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not add member"}})
			return
		}
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not add member"}})
		return
	default:
		if err := tenant.Unscoped(h.DB).Model(&models.OrganizationMember{}).
			Where("user_id = ? AND organization_id = ?", in.UserID, orgID).
			Updates(map[string]any{"role_id": in.RoleID, "role": memberRole}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not add member"}})
			return
		}
		member.CreatedAt = existing.CreatedAt
	}
	// Outside the branches, so it fires for a new member and for one whose
	// role changed. Not fatal: the membership is written, and refusing the
	// response now would say the add failed when it did not.
	if h.Hooks.AfterMemberAdded != nil {
		if err := h.Hooks.AfterMemberAdded(c.Request.Context(), h.DB, orgID, in.UserID, memberRole); err != nil {
			log.Printf("organization: AfterMemberAdded hook failed for %s in %s: %v", in.UserID, orgID, err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": member, "message": "Member added"})
}

// RemoveMember removes a user from an organization.
func (h *OrganizationHandler) RemoveMember(c *gin.Context) {
	orgID := c.Param("id")
	if !h.canManageMembers(c, orgID) {
		return
	}

	// The owner keeps access, or an organization can be orphaned with nobody
	// able to administer it.
	var org models.Organization
	if err := tenant.Unscoped(h.DB).Where("id = ?", orgID).First(&org).Error; err == nil {
		if org.OwnerID == c.Param("userId") {
			c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": "The owner cannot be removed"}})
			return
		}
	}

	if err := tenant.Unscoped(h.DB).
		Where("organization_id = ? AND user_id = ?", orgID, c.Param("userId")).
		Delete(&models.OrganizationMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not remove member"}})
		return
	}
	if h.Hooks.AfterMemberRemoved != nil {
		if err := h.Hooks.AfterMemberRemoved(c.Request.Context(), h.DB, orgID, c.Param("userId")); err != nil {
			log.Printf("organization: AfterMemberRemoved hook failed for %s in %s: %v", c.Param("userId"), orgID, err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"message": "Member removed"})
}

// Leave removes the caller's membership, but the owner must transfer ownership
// first so the organization can never be orphaned.
func (h *OrganizationHandler) Leave(c *gin.Context) {
	orgID := c.Param("id")
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	var org models.Organization
	if err := tenant.Unscoped(h.DB).Where("id = ? AND active = ?", orgID, true).First(&org).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code":"NOT_FOUND", "message":"Organization not found"}})
		return
	}
	if org.OwnerID == uid {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code":"OWNER_TRANSFER_REQUIRED", "message":"Transfer ownership before leaving this organization"}})
		return
	}
	result := tenant.Unscoped(h.DB).Where("organization_id = ? AND user_id = ?", orgID, uid).Delete(&models.OrganizationMember{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not leave organization"}})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code":"NOT_FOUND", "message":"Organization membership not found"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message":"You left the organization"})
}

type organizationLabelsInput struct {
	OwnerLabel string ~json:"owner_label"~
	AdminLabel string ~json:"admin_label"~
	MemberLabel string ~json:"member_label"~
}

// UpdateLabels changes only display text. Authorization and role keys remain
// stable so terminology customization cannot change what a member may do.
func (h *OrganizationHandler) UpdateLabels(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code":"FORBIDDEN", "message":"Only the organization owner may change role labels"}})
		return
	}
	var in organizationLabelsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code":"VALIDATION_ERROR", "message":"Role labels are invalid"}})
		return
	}
	labels := map[string]string{"owner_label":strings.TrimSpace(in.OwnerLabel), "admin_label":strings.TrimSpace(in.AdminLabel), "member_label":strings.TrimSpace(in.MemberLabel)}
	for key, value := range labels {
		if value == "" || len([]rune(value)) > 40 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code":"VALIDATION_ERROR", "message":key + " must contain 1 to 40 characters"}})
			return
		}
	}
	// A struct update, not a map: Organization.BeforeUpdate bumps version with
	// SetColumn, and GORM's SetColumn cannot apply to a map dest ("unsupported
	// data"), which made every label save answer 500.
	update := models.Organization{
		OwnerLabel:  labels["owner_label"],
		AdminLabel:  labels["admin_label"],
		MemberLabel: labels["member_label"],
	}
	if err := tenant.Unscoped(h.DB).Model(&models.Organization{}).
		Select("owner_label", "admin_label", "member_label").
		Where("id = ? AND active = ?", orgID, true).
		Updates(update).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not update role labels"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data":labels, "message":"Role labels updated"})
}

type transferOrganizationInput struct { UserID string ~json:"user_id" binding:"required"~ }

// TransferOwner requires the new owner to already be a member and keeps the
// previous owner as an organization admin, so the transfer cannot orphan data.
func (h *OrganizationHandler) TransferOwner(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code":"FORBIDDEN", "message":"Only the current owner may transfer ownership"}})
		return
	}
	var in transferOrganizationInput
	if err := c.ShouldBindJSON(&in); err != nil || in.UserID == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code":"VALIDATION_ERROR", "message":"A member user_id is required"}})
		return
	}
	current, _ := c.Get("user_id")
	currentID, _ := current.(string)
	if currentID == in.UserID {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code":"VALIDATION_ERROR", "message":"Choose another organization member"}})
		return
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var member models.OrganizationMember
		if err := tenant.Unscoped(tx).Where("organization_id = ? AND user_id = ?", orgID, in.UserID).First(&member).Error; err != nil { return gorm.ErrRecordNotFound }
		transfer := tenant.Unscoped(tx).Model(&models.Organization{}).Where("id = ? AND owner_id = ? AND active = ?", orgID, currentID, true).Update("owner_id", in.UserID)
		if transfer.Error != nil { return transfer.Error }
		if transfer.RowsAffected == 0 { return gorm.ErrRecordNotFound }
		if err := tenant.Unscoped(tx).Model(&models.OrganizationMember{}).Where("organization_id = ? AND user_id = ?", orgID, in.UserID).Update("role", "owner").Error; err != nil { return err }
		return tenant.Unscoped(tx).Model(&models.OrganizationMember{}).Where("organization_id = ? AND user_id = ?", orgID, currentID).Update("role", "admin").Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code":"NOT_FOUND", "message":"Organization member not found"}})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not transfer ownership"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message":"Organization ownership transferred"})
}

// Archive disables access without deleting tenant-owned records.
func (h *OrganizationHandler) Archive(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isOwner(c, orgID) {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code":"FORBIDDEN", "message":"Only the organization owner may archive it"}})
		return
	}
	result := tenant.Unscoped(h.DB).Model(&models.Organization{}).Where("id = ? AND active = ?", orgID, true).Update("active", false)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not archive organization"}})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code":"NOT_FOUND", "message":"Organization not found"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message":"Organization archived; its data has been retained"})
}

// Restore reactivates an archived organization without changing its data.
func (h *OrganizationHandler) Restore(c *gin.Context) {
	orgID := c.Param("id")
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	result := tenant.Unscoped(h.DB).Model(&models.Organization{}).Where("id = ? AND owner_id = ? AND active = ?", orgID, uid, false).Update("active", true)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code":"INTERNAL_ERROR", "message":"Could not restore organization"}})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code":"NOT_FOUND", "message":"Archived organization not found"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message":"Organization restored"})
}

// The permissions a per-organization role carries so a customer's own
// administrator can run their organization. Nothing grants either by default:
// until somebody authors such a role, only the organization's owner and a
// platform administrator can do these things.
//
// Two segments, because that is the scheme: a key is "<feature>.<action>" and
// authz.Keys() builds every valid one from the catalogue. Before v3.442.0 the
// first of these had three segments, under the organizations prefix, and so
// could not be authored through the roles UI (an unknown permission), could
// not be saved into an organization role (that prefix is forbidden there), and
// was never in the catalogue at all. Nothing can hold the old name.
const (
	PermissionMembersManage = "orgmembers.manage"
	PermissionRolesManage   = "orgroles.manage"
)

// orgAdminKeys are the keys an organization's OWNER may hand out without
// holding them, so that delegation works at all. See grantsBeyondAuthor.
var orgAdminKeys = []string{PermissionMembersManage, PermissionRolesManage}

// canManageMembers reports whether the caller may change who belongs to this
// organization, writing the refusal when they may not.
//
// Membership alone used to be the whole check, and it is not a check: an
// ordinary member could POST their own user id with the ADMIN role's id, and
// addOrgGrants then merged that role's grants into every request they made
// inside the organization. Reproduced on a fresh project: the same GET
// /api/users answered 403 before the call and 200 after it. See grit#130.
//
// Who may: a platform administrator, the organization's owner, or a member
// whose grants carry orgmembers.manage. That last is what a
// per-organization role gives a customer's own administrator, and until a
// project defines such a role only the owner can do it, which is the safe
// default rather than the convenient one.
func (h *OrganizationHandler) canManageMembers(c *gin.Context, orgID string) bool {
	if !h.isMember(c, orgID) {
		return false
	}
	if authz.IsAdmin(c) || len(authz.Beyond(authz.CallerGrants(c), []string{PermissionMembersManage})) == 0 {
		return true
	}

	if h.isOwner(c, orgID) {
		return true
	}

	c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN",
		"message": "Only the organization's owner can change who belongs to it"}})
	return false
}

// canManageRoles reports whether the caller may author this organization's own
// roles, writing the refusal when they may not.
//
// The same three as member management: a platform administrator, the
// organization's owner, or a member holding orgroles.manage. Authoring a role
// is how permissions enter an organization, so it is guarded at least as
// tightly as handing one out.
func (h *OrganizationHandler) canManageRoles(c *gin.Context, orgID string) bool {
	if !h.isMember(c, orgID) {
		return false
	}
	if authz.IsAdmin(c) || len(authz.Beyond(authz.CallerGrants(c), []string{PermissionRolesManage})) == 0 {
		return true
	}
	if h.isOwner(c, orgID) {
		return true
	}

	c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN",
		"message": "Only the organization's owner can change its roles"}})
	return false
}

// isOwner reports whether the caller owns the organization. It answers nothing
// to the caller: a refusal is the calling check's to write, with its own
// wording.
func (h *OrganizationHandler) isOwner(c *gin.Context, orgID string) bool {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	if uid == "" {
		return false
	}

	var org models.Organization
	if err := tenant.Unscoped(h.DB).WithContext(c.Request.Context()).
		Where("id = ?", orgID).First(&org).Error; err != nil {
		return false
	}
	return org.OwnerID != "" && org.OwnerID == uid
}

// roleBeyondCaller says why the caller may not hand out this role, or "" when
// they may.
//
// The ceiling is grantsBeyondAuthor, the SAME one that decides what may be
// written into a role. It used to be authz.CannotGrant on its own, and the two
// disagreed: the organization's owner could author the role that delegates
// member management and then could not hand it to anybody, because handing it
// out was measured against grants they personally hold and an owner holds
// none. Two defensible rules, in two places, that between them made the
// feature impossible. See grit#130.
//
// A role id that matches nothing grants nothing and is allowed through, which
// is the same answer as sending no role at all.
func (h *OrganizationHandler) roleBeyondCaller(c *gin.Context, orgID, roleID string) string {
	if roleID == "" || authz.IsAdmin(c) {
		return ""
	}

	var role models.Role
	if err := h.DB.WithContext(c.Request.Context()).Where("id = ?", roleID).First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ""
		}
		return "The role could not be checked"
	}

	// Another organization's role is not this organization's to hand out. The
	// id was the only thing checked before, so one customer could give their
	// member a role another customer owns, and that customer's next edit to it
	// changed what the first one's people could do. That is the complaint
	// grit#130 opens with, arriving by a different door.
	if role.OwnerOrgID != "" && role.OwnerOrgID != orgID {
		return "That role belongs to another organization"
	}
	if strings.EqualFold(role.Name, models.RoleAdmin) {
		return "Only an administrator can grant the " + role.Name + " role"
	}
	if why := h.grantsBeyondAuthor(c, orgID, role.GrantsList()); len(why) > 0 {
		return "The " + role.Name + " role grants more than you may hand out. " +
			strings.Join(why, " ")
	}
	return ""
}

type orgRoleInput struct {
	Name        string   ~json:"name" binding:"required"~
	Description string   ~json:"description"~
	Grants      []string ~json:"grants"~
}

// Roles lists the roles this organization defines for itself.
//
// Any member may read them: picking a role for a new colleague means seeing
// the names, and the names are not a secret from the people they apply to.
// The platform's own roles are NOT in this list, and an organization cannot
// read or assign them.
func (h *OrganizationHandler) Roles(c *gin.Context) {
	orgID := c.Param("id")
	if !h.isMember(c, orgID) {
		return
	}
	roles, err := h.roles().ForOrg(c.Request.Context(), orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not load roles"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": roles})
}

// CreateRole authors a role owned by this organization.
//
// What may go in it: the organization's own administration, and permissions on
// models that are tenant-owned. Anything else has to come from a grant the
// author holds. See grantsBeyondAuthor.
func (h *OrganizationHandler) CreateRole(c *gin.Context) {
	orgID := c.Param("id")
	if !h.canManageRoles(c, orgID) {
		return
	}

	var in orgRoleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Name is required"}})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Name is required"}})
		return
	}
	if !h.grantsAcceptable(c, orgID, in.Grants) {
		return
	}

	taken, err := h.roles().NameTakenFor(c.Request.Context(), orgID, in.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check the name"}})
		return
	}
	if taken {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CONFLICT", "message": "This organization already has a role with that name"}})
		return
	}

	role := models.Role{Name: in.Name, Description: in.Description, OwnerOrgID: orgID}
	if err := role.SetGrants(in.Grants); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not store the permissions"}})
		return
	}
	// The service checks the organization ceiling again on the way in, which
	// is deliberate duplication: this handler is not the only writer, and the
	// one that matters is the one closest to the database.
	if err := h.roles().Create(c.Request.Context(), &role); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": err.Error()}})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": role, "message": "Role created"})
}

// UpdateRole changes one of this organization's own roles.
func (h *OrganizationHandler) UpdateRole(c *gin.Context) {
	orgID := c.Param("id")
	if !h.canManageRoles(c, orgID) {
		return
	}

	// By owner as well as by id, so another organization's role cannot be
	// edited by passing its id. A role that exists and belongs to somebody
	// else answers 404, the same as one that does not exist.
	role, err := h.roles().OwnedBy(c.Request.Context(), orgID, c.Param("roleId"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Role not found"}})
		return
	}

	var in orgRoleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Name is required"}})
		return
	}
	if !h.grantsAcceptable(c, orgID, in.Grants) {
		return
	}

	if name := strings.TrimSpace(in.Name); name != "" && name != role.Name {
		taken, err := h.roles().NameTakenFor(c.Request.Context(), orgID, name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check the name"}})
			return
		}
		if taken {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CONFLICT", "message": "This organization already has a role with that name"}})
			return
		}
		role.Name = name
	}
	role.Description = in.Description
	if err := role.SetGrants(in.Grants); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not store the permissions"}})
		return
	}
	if err := h.roles().Save(c.Request.Context(), role); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": err.Error()}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": role, "message": "Role updated"})
}

// DeleteRole removes one of this organization's own roles.
//
// A role somebody still holds is refused rather than deleted, because deleting
// it changes what those people can do without anyone deciding that.
func (h *OrganizationHandler) DeleteRole(c *gin.Context) {
	orgID := c.Param("id")
	if !h.canManageRoles(c, orgID) {
		return
	}

	role, err := h.roles().OwnedBy(c.Request.Context(), orgID, c.Param("roleId"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Role not found"}})
		return
	}

	var held int64
	if err := tenant.Unscoped(h.DB).WithContext(c.Request.Context()).
		Model(&models.OrganizationMember{}).
		Where("organization_id = ? AND role_id = ?", orgID, role.ID).
		Count(&held).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not check who holds the role"}})
		return
	}
	if held > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "CONFLICT",
			"message": "This role is held by members. Move them to another role first."}})
		return
	}

	if err := h.roles().Delete(c.Request.Context(), role); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Could not delete the role"}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Role deleted"})
}

// grantsAcceptable checks the permissions a caller is putting in a role and
// writes the refusal itself. Three questions, in order of how much they cost.
func (h *OrganizationHandler) grantsAcceptable(c *gin.Context, orgID string, grants []string) bool {
	if bad := unknownOrgGrants(grants); len(bad) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "VALIDATION_ERROR",
			"message": "Unknown permissions: " + strings.Join(bad, ", ")}})
		return false
	}
	// What an organization role may hold at all: not the platform's own
	// administration, and never a wildcard. The same check the service runs.
	probe := models.Role{OwnerOrgID: orgID}
	if err := probe.SetGrants(grants); err == nil {
		if err := services.CheckOrgRoleGrants(&probe); err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": err.Error()}})
			return false
		}
	}
	if why := h.grantsBeyondAuthor(c, orgID, grants); len(why) > 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN",
			"message": strings.Join(why, " ")}})
		return false
	}
	return true
}

// unknownOrgGrants returns the keys that are not real permissions.
//
// The catalogue, plus the two keys that administer an organization. Those two
// are deliberately not in the catalogue: they mean nothing in a platform role,
// and offering them on the operator's roles page would invite somebody to
// grant "manage every organization's members", which is not what the handlers
// that read them do.
func unknownOrgGrants(grants []string) (bad []string) {
	known := map[string]bool{}
	for _, k := range authz.Keys() {
		known[k] = true
	}
	for _, k := range orgAdminKeys {
		known[k] = true
	}
	for _, g := range grants {
		g = strings.TrimSpace(g)
		// "*" is not unknown, it is all of them. CheckOrgRoleGrants refuses it
		// and says why; calling it an unknown permission here sent somebody
		// looking for a typo.
		if g == "*" || known[g] {
			continue
		}
		bad = append(bad, g)
	}
	return bad
}

// grantsBeyondAuthor returns, for each permission this caller may not hand
// out, a sentence saying why. Empty means they may hand out all of them.
//
// The ceiling is the author's own grants, as on the platform: a role carrying
// a permission its author does not hold is how somebody climbs. A member
// holding orgroles.manage is held to exactly that.
//
// The organization's OWNER is held to a wider one, because they hold no role
// by default: a ceiling of "only what you hold" would have refused them every
// role they tried to write, including the one that delegates their own job,
// and the feature would exist and refuse its only user. What they may hand out
// without holding it is in whyNotDelegable.
//
// Wildcards do not reach here: CheckOrgRoleGrants refuses "*" first, with its
// own wording.
func (h *OrganizationHandler) grantsBeyondAuthor(c *gin.Context, orgID string, grants []string) []string {
	if authz.IsAdmin(c) {
		return nil
	}
	owner := h.isOwner(c, orgID)

	var why []string
	var plainly []string
	for _, g := range authz.CannotGrant(c, grants) {
		if !owner {
			plainly = append(plainly, g)
			continue
		}
		if reason := h.whyNotDelegable(g); reason != "" {
			why = append(why, reason)
		}
	}
	if len(plainly) > 0 {
		why = append(why, "You cannot grant permissions you do not hold: "+
			strings.Join(plainly, ", ")+".")
	}
	return why
}

// whyNotDelegable says why an organization's owner may not put this permission
// in one of their roles, or "" when they may.
//
// Two things qualify. The keys that administer the organization itself, which
// have no model behind them. And a permission whose model is TENANT-OWNED,
// which is the real test and the one the forbidden-prefix list cannot make:
//
// "products.view" in an organization role is safe exactly when products
// carries org_id, because the tenant callback then scopes every read to the
// organization in the request, and a member holding it sees their own rows.
// Without org_id nothing scopes the query and the same grant hands them every
// organization's products. Same permission, same role, opposite blast radius,
// and only the schema knows which.
//
// So the schema is asked. The convention a permission key rests on is that a
// resource's feature key is its table name: "products.view" on the products
// table, the same name /api/products serves.
//
// The reason is spelled out because the first version of this said "you cannot
// grant permissions you do not hold", which is true and is not the reason: the
// fix it implies is to grant the owner that permission, which opens the very
// hole the refusal exists to close.
func (h *OrganizationHandler) whyNotDelegable(key string) string {
	if isOrgAdminKey(key) {
		return ""
	}
	feature := key
	if i := strings.Index(key, "."); i > 0 {
		feature = key[:i]
	}
	if feature == "" {
		return "\"" + key + "\" is not a permission on anything."
	}
	if !h.DB.Migrator().HasTable(feature) {
		return "\"" + key + "\" has no table behind it (" + feature +
			"), so this organization cannot own what it grants."
	}
	if !h.DB.Migrator().HasColumn(feature, tenant.ColumnName) {
		return "\"" + key + "\" cannot go in an organization's role because " +
			feature + " is not tenant-owned: it has no " + tenant.ColumnName +
			" column, so nothing scopes it and a member holding this would see " +
			"every organization's " + feature + ". Embed tenant.Owned in the " +
			feature + " model and migrate, or grant it through a platform role."
	}
	return ""
}

func isOrgAdminKey(key string) bool {
	for _, k := range orgAdminKeys {
		if key == k {
			return true
		}
	}
	return false
}

// isMember verifies the caller belongs to the organization, writing a 404 and
// returning false when they do not.
//
// 404 rather than 403: a 403 confirms the organization exists, which lets an
// attacker enumerate tenants.
func (h *OrganizationHandler) isMember(c *gin.Context, orgID string) bool {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)

	var count int64
	tenant.Unscoped(h.DB).Model(&models.OrganizationMember{}).
		Where("user_id = ? AND organization_id = ?", uid, orgID).Count(&count)
	if count == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Organization not found"}})
		return false
	}
	return true
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
`
	return strings.ReplaceAll(strings.ReplaceAll(src, "~", "`"), "{{MODULE}}", ctx.Module)
}

// mtTenantTests emits isolation tests into the generated project.
//
// These matter more than most generated tests: they assert that a query for one
// organization cannot see another's rows, and that an unscoped context fails
// CLOSED. A regression here is a data breach, not a bug.
func mtTenantTests(ctx Context) string {
	src := `package tenant_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"{{MODULE}}/internal/tenant"
)

// Widget is a tenant-owned model for these tests.
type Widget struct {
	ID   string ~gorm:"primarykey;size:36"~
	Name string
	tenant.Owned
}

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Widget{}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.RegisterScoping(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func seed(t *testing.T, db *gorm.DB, org, id, name string) {
	t.Helper()
	ctx := tenant.WithOrg(context.Background(), org)
	if err := db.WithContext(ctx).Create(&Widget{ID: id, Name: name}).Error; err != nil {
		t.Fatal(err)
	}
}

// org is an organizations row, as ForEach reads it.
//
// Declared here rather than imported from models, for the same reason ForEach
// reads the table by name: models embeds tenant.Owned, so the tenant package
// and its test cannot import it without a cycle. The columns are the three
// ForEach actually looks at.
type org struct {
	ID        string ~gorm:"primarykey;size:36"~
	Name      string
	Active    bool ~gorm:"not null"~
	DeletedAt gorm.DeletedAt
}

func (org) TableName() string { return "organizations" }

func orgDB(t *testing.T, rows ...org) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&org{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// ForEach runs the work once per organization, with that organization set.
//
// The ctx is the point. A sweep that loops organizations and forgets to set
// the tenant reads every tenant's rows into one organization's work, and the
// query returns MORE rows rather than erroring, which is the failure no test
// catches by accident.
func TestForEachSetsTheOrganization(t *testing.T) {
	db := orgDB(t,
		org{ID: "org-a", Name: "A", Active: true},
		org{ID: "org-b", Name: "B", Active: true},
	)

	var seen []string
	err := tenant.ForEach(context.Background(), db, func(ctx context.Context, id string) error {
		fromCtx, ok := tenant.FromContext(ctx)
		if !ok {
			t.Error("no organization on the context, so every query inside this " +
				"callback is unscoped or refused")
		}
		if fromCtx != id {
			t.Errorf("the context says %q and the argument says %q", fromCtx, id)
		}
		seen = append(seen, id)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != "org-a" || seen[1] != "org-b" {
		t.Errorf("swept %v, want org-a then org-b in order", seen)
	}
}

// Inactive and deleted organizations are skipped.
//
// The deleted one is the case worth a test: ForEach reads the table by name,
// and a query made that way does not get GORM's deleted_at scope, so without
// an explicit condition a sweep processes every organization anybody ever
// deleted. Which for a billing sweep means invoicing them.
func TestForEachSkipsInactiveAndDeleted(t *testing.T) {
	db := orgDB(t,
		org{ID: "live", Name: "Live", Active: true},
		org{ID: "suspended", Name: "Suspended", Active: false},
	)
	if err := db.Create(&org{ID: "gone", Name: "Gone", Active: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&org{ID: "gone"}).Error; err != nil {
		t.Fatal(err)
	}

	var seen []string
	if err := tenant.ForEach(context.Background(), db, func(ctx context.Context, id string) error {
		seen = append(seen, id)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != "live" {
		t.Errorf("swept %v, want only the live organization", seen)
	}
}

// One organization's failure does not stop the rest.
//
// A sweep that returns at the first error leaves every organization after it
// unprocessed, and the symptom is one customer saying their invoices stopped
// arriving while everybody else's kept coming.
func TestForEachKeepsGoingAfterAFailure(t *testing.T) {
	db := orgDB(t,
		org{ID: "org-a", Name: "A", Active: true},
		org{ID: "org-b", Name: "B", Active: true},
		org{ID: "org-c", Name: "C", Active: true},
	)

	var seen []string
	boom := errors.New("smtp timeout")
	err := tenant.ForEach(context.Background(), db, func(ctx context.Context, id string) error {
		seen = append(seen, id)
		if id == "org-b" {
			return boom
		}
		return nil
	})

	if len(seen) != 3 {
		t.Errorf("swept %v, want all three: a failure stopped the sweep", seen)
	}
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the underlying failure to be reachable", err)
	}
	// And it says which organization, because "smtp timeout" on its own sends
	// somebody to read the whole sweep.
	if err == nil || !strings.Contains(err.Error(), "org-b") {
		t.Errorf("the error does not name the organization that failed: %v", err)
	}
}

// A batch insert is the ordinary GORM way to add several rows, and it reaches
// the stamp callback with a slice rather than a struct. Before the callback
// handled both, this panicked inside reflect and took the process down.
func TestStamp_BatchCreate(t *testing.T) {
	db := newDB(t)
	ctx := tenant.WithOrg(context.Background(), "org-a")

	rows := []Widget{{ID: "w1", Name: "one"}, {ID: "w2", Name: "two"}}
	if err := db.WithContext(ctx).Create(&rows).Error; err != nil {
		t.Fatalf("batch create: %v", err)
	}
	for _, r := range rows {
		if r.OrgID != "org-a" {
			t.Errorf("row %s has org %q, want org-a", r.ID, r.OrgID)
		}
	}

	// And the rows that landed are scoped, not just the structs in memory.
	var found []Widget
	if err := db.WithContext(ctx).Find(&found).Error; err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("read back %d rows, want 2", len(found))
	}
}

// Slices of pointers are just as common, and a pointer has no fields to set
// either: the element has to be dereferenced first.
func TestStamp_BatchCreatePointers(t *testing.T) {
	db := newDB(t)
	ctx := tenant.WithOrg(context.Background(), "org-b")

	rows := []*Widget{{ID: "p1", Name: "one"}, {ID: "p2", Name: "two"}}
	if err := db.WithContext(ctx).Create(&rows).Error; err != nil {
		t.Fatalf("batch create: %v", err)
	}
	for _, r := range rows {
		if r.OrgID != "org-b" {
			t.Errorf("row %s has org %q, want org-b", r.ID, r.OrgID)
		}
	}
}

// An explicit organization still wins over the one on the context, the same
// as it does for a single row.
func TestStamp_BatchCreateKeepsAnExplicitOrg(t *testing.T) {
	db := newDB(t)
	ctx := tenant.WithOrg(context.Background(), "org-a")

	rows := []Widget{
		{ID: "m1", Name: "default"},
		{ID: "m2", Name: "explicit", Owned: tenant.Owned{OrgID: "org-z"}},
	}
	if err := db.WithContext(ctx).Create(&rows).Error; err != nil {
		t.Fatalf("batch create: %v", err)
	}
	if rows[0].OrgID != "org-a" {
		t.Errorf("m1 has org %q, want org-a", rows[0].OrgID)
	}
	if rows[1].OrgID != "org-z" {
		t.Errorf("m2 has org %q; an explicit value must not be overwritten", rows[1].OrgID)
	}
}

// The core guarantee: one organization cannot read another's rows.
func TestScoping_IsolatesOrganizations(t *testing.T) {
	db := newDB(t)
	seed(t, db, "org-a", "w1", "alpha")
	seed(t, db, "org-b", "w2", "beta")

	var got []Widget
	ctx := tenant.WithOrg(context.Background(), "org-a")
	if err := db.WithContext(ctx).Find(&got).Error; err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 {
		t.Fatalf("org-a saw %d widgets, want 1 — CROSS-TENANT LEAK", len(got))
	}
	if got[0].Name != "alpha" {
		t.Errorf("org-a saw %q", got[0].Name)
	}
}

// Create stamps the active organization, so a row cannot land in the wrong one.
func TestScoping_StampsOrgOnCreate(t *testing.T) {
	db := newDB(t)
	seed(t, db, "org-a", "w1", "alpha")

	var w Widget
	if err := tenant.Unscoped(db).Where("id = ?", "w1").First(&w).Error; err != nil {
		t.Fatal(err)
	}
	if w.OrgID != "org-a" {
		t.Errorf("OrgID = %q, want org-a", w.OrgID)
	}
}

// No active organization must FAIL, not silently return everything. This is the
// property that makes the whole design safe.
func TestScoping_FailsClosedWithoutOrg(t *testing.T) {
	db := newDB(t)
	seed(t, db, "org-a", "w1", "alpha")

	var got []Widget
	err := db.WithContext(context.Background()).Find(&got).Error
	if err == nil {
		t.Fatalf("query without an organization returned %d rows; it must error", len(got))
	}
}

// Updates and deletes are scoped too — otherwise one tenant could modify
// another's data even without reading it.
func TestScoping_UpdateAndDeleteAreScoped(t *testing.T) {
	db := newDB(t)
	seed(t, db, "org-a", "w1", "alpha")
	seed(t, db, "org-b", "w2", "beta")

	ctxA := tenant.WithOrg(context.Background(), "org-a")
	if err := db.WithContext(ctxA).Model(&Widget{}).Where("1 = 1").Update("name", "hacked").Error; err != nil {
		t.Fatal(err)
	}
	var b Widget
	tenant.Unscoped(db).Where("id = ?", "w2").First(&b)
	if b.Name != "beta" {
		t.Errorf("org-a modified org-b's row: %q", b.Name)
	}

	if err := db.WithContext(ctxA).Where("1 = 1").Delete(&Widget{}).Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	tenant.Unscoped(db).Model(&Widget{}).Where("id = ?", "w2").Count(&count)
	if count != 1 {
		t.Error("org-a deleted org-b's row")
	}
}

// Unscoped is the deliberate escape hatch for cross-tenant work.
func TestUnscoped_SeesEverything(t *testing.T) {
	db := newDB(t)
	seed(t, db, "org-a", "w1", "alpha")
	seed(t, db, "org-b", "w2", "beta")

	var all []Widget
	if err := tenant.Unscoped(db).Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Errorf("Unscoped saw %d widgets, want 2", len(all))
	}
}

// A handle kept in a variable has to behave like a fresh one every time.
//
// Unscoped used to return GORM's chainable instance, which shares one
// Statement across every call made on it, so a kept handle carried the
// previous call's WHERE clause and its error into the next (grit#103):
//
//	tx = tenant.Unscoped(tx)
//	tx.Where("slug = ?", slug).Take(&existing)  // ErrRecordNotFound
//	return tx.Create(&org).Error                // also "record not found"
//
// The one-shot form in the doc comment was always fine, and keeping the
// handle is the natural next step, so the failure found people who had done
// nothing wrong and pointed nowhere near scoping.
func TestUnscoped_HandleDoesNotLeakBetweenStatements(t *testing.T) {
	db := newDB(t)

	un := tenant.Unscoped(db)

	// A miss, which is expected here and must not be contagious.
	var found Widget
	err := un.Where("name = ?", "nothing-by-this-name").Take(&found).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected the lookup to miss, got %v", err)
	}

	if err := un.Create(&Widget{ID: "w1", Name: "after a miss"}).Error; err != nil {
		t.Fatalf("the create inherited the previous call's error: %v", err)
	}
	if err := un.Create(&Widget{ID: "w2", Name: "second"}).Error; err != nil {
		t.Fatal(err)
	}

	// And two reads must not combine their conditions into one that matches
	// nothing.
	var first, second []Widget
	if err := un.Where("name = ?", "after a miss").Find(&first).Error; err != nil {
		t.Fatal(err)
	}
	if err := un.Where("name = ?", "second").Find(&second).Error; err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(second) != 1 {
		t.Errorf("two reads through one handle combined their conditions: got %d and %d, want 1 and 1",
			len(first), len(second))
	}
}

// Models without an OrgID are untouched — users, roles and settings are global.
func TestScoping_IgnoresNonTenantModels(t *testing.T) {
	type Global struct {
		ID   string ~gorm:"primarykey;size:36"~
		Name string
	}
	db := newDB(t)
	if err := db.AutoMigrate(&Global{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&Global{ID: "g1", Name: "x"}).Error; err != nil {
		t.Fatalf("a non-tenant model must not require an organization: %v", err)
	}
	var got []Global
	if err := db.Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Errorf("non-tenant query returned %d rows, want 1", len(got))
	}
}

// ── Scan, Rows and Row ───────────────────────────────────────────────────
//
// GORM's Scan does NOT go through the Query callback. It calls Rows(), which
// executes the ROW processor:
//
//	func (db *DB) Scan(dest any) *DB      { ... tx.Rows() ... }
//	func (db *DB) Rows() (*sql.Rows, err) { tx.callbacks.Row().Execute(tx) }
//
// Scoping was once registered on Query, Update, Delete and Create but not
// Row, so Find and First behaved while Scan read every organization's rows.
// The ordinary reads behaving is what hid it: the leak was only on the
// aggregate paths, and the generated insights are built entirely from those.
//
// Reported by a Grit user who found it in their own multi-tenant project.

func seedBothOrgs(t *testing.T, db *gorm.DB) {
	t.Helper()
	seed(t, db, "org-a", "a1", "alpha")
	seed(t, db, "org-b", "b1", "bravo")
	seed(t, db, "org-b", "b2", "charlie")
}

func TestScan_IsScoped(t *testing.T) {
	db := newDB(t)
	seedBothOrgs(t, db)

	ctx := tenant.WithOrg(context.Background(), "org-a")
	var got []Widget
	if err := db.WithContext(ctx).Model(&Widget{}).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Scan returned %d rows, want 1.\n\n"+
			"This organization can read another's data. Check that "+
			"RegisterScoping still registers the Row callback: Scan goes "+
			"through Row, not Query.", len(got))
	}
}

func TestRows_IsScoped(t *testing.T) {
	db := newDB(t)
	seedBothOrgs(t, db)

	ctx := tenant.WithOrg(context.Background(), "org-a")
	rows, err := db.WithContext(ctx).Model(&Widget{}).Rows()
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	seen := 0
	for rows.Next() {
		seen++
	}
	if seen != 1 {
		t.Fatalf("Rows() yielded %d rows, want 1", seen)
	}
}

// The shape the generated insights use: a grouped COUNT(*) through Scan.
// paginate/insights.go does this for the time series and for every breakdown
// column, so an unscoped Row callback means an organization's own admin
// screen counts everybody's rows.
func TestAggregateScan_IsScoped(t *testing.T) {
	db := newDB(t)
	seedBothOrgs(t, db)

	type slice struct {
		Value string
		Count int64
	}

	ctx := tenant.WithOrg(context.Background(), "org-a")
	var out []slice
	err := db.WithContext(ctx).Model(&Widget{}).
		Select("name AS value, COUNT(*) AS count").
		Group("value").
		Scan(&out).Error
	if err != nil {
		t.Fatal(err)
	}

	var total int64
	for _, s := range out {
		total += s.Count
	}
	if total != 1 {
		t.Fatalf("the breakdown counted %d rows, want 1. This organization's "+
			"insights are counting every organization's rows.", total)
	}
}

// Raw SQL has no parsed schema, so it is not scoped and is not meant to be.
// Pinned so that scoping Row is never mistaken for making raw queries safe.
func TestRaw_IsNotScoped(t *testing.T) {
	db := newDB(t)
	seedBothOrgs(t, db)

	ctx := tenant.WithOrg(context.Background(), "org-a")
	var n int64
	if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM widgets").Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("raw count is %d, want 3. Raw SQL is deliberately unscoped: "+
			"write the org filter yourself, or go through the model.", n)
	}
}
`
	return strings.ReplaceAll(strings.ReplaceAll(src, "~", "`"), "{{MODULE}}", ctx.Module)
}

// mtMiddlewareTests emits the test for how the active organization is
// resolved, which is the part of this plugin a client depends on and cannot
// see.
//
// It exists because the resolution rules are not visible from the code that
// calls them. A request carries no organization most of the time, and which
// one it gets decided by the membership rows, the route it arrived on, and
// what the account last chose. Each of those is one line in the middleware and
// an hour of debugging when it is wrong, since a wrong answer is a 404 on
// every endpoint rather than an error anybody can read.
//
// Gating the stamp on a deliberate choice was found by running exactly these
// cases: before it, opening /organizations/:id recorded that organization as
// the working one, so reading another organization's settings moved where the
// next unnamed request landed.
func mtMiddlewareTests(ctx Context) string {
	src := `package middleware

// Which organization a request is scoped to, and why.
//
// Clients send X-Organization-ID only when somebody has deliberately chosen an
// organization. Every other request names none and the server works it out, so
// these cases are the contract the whole front end rests on.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"{{MODULE}}/internal/models"
)

const (
	tenantTestAlpha = "org-alpha"
	tenantTestBeta  = "org-beta"
	tenantTestUser  = "user-ada"
)

// tenantTestDB holds exactly one connection: every connection to ":memory:"
// gets its own empty database, so a second one finds no memberships and the
// middleware answers for a reason that has nothing to do with the test.
func tenantTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&models.Organization{}, &models.OrganizationMember{}))
	return db
}

// tenantTestTwoOrgs gives the user a membership in each, alpha the older.
func tenantTestTwoOrgs(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, org := range []models.Organization{
		{ID: tenantTestAlpha, Name: "Alpha", Slug: "alpha", Active: true},
		{ID: tenantTestBeta, Name: "Beta", Slug: "beta", Active: true},
	} {
		require.NoError(t, db.Create(&org).Error)
	}
	// Explicit times: two inserts in the same millisecond would leave the
	// tiebreak below testing nothing.
	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)
	for _, member := range []models.OrganizationMember{
		{UserID: tenantTestUser, OrganizationID: tenantTestAlpha, Role: "admin", CreatedAt: older},
		{UserID: tenantTestUser, OrganizationID: tenantTestBeta, Role: "member", CreatedAt: newer},
	} {
		require.NoError(t, db.Create(&member).Error)
	}
}

// tenantTestRouter is the middleware with the three route shapes it treats
// differently, each reporting the organization it was scoped to.
func tenantTestRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", tenantTestUser)
		c.Next()
	})
	router.Use(Tenant(db))

	report := func(c *gin.Context) {
		active, _ := c.Get("org_id")
		scoped, _ := active.(string)
		c.JSON(http.StatusOK, gin.H{"org": scoped})
	}
	router.GET("/api/probe", report)
	router.GET("/api/auth/me", report)
	router.GET("/api/organizations/:id", report)
	return router
}

// tenantTestScope returns the status, and on success the organization the
// middleware resolved, otherwise the error code it answered with.
func tenantTestScope(t *testing.T, router *gin.Engine, path, header string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if header != "" {
		request.Header.Set("X-Organization-ID", header)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var body struct {
		Org   string ~json:"org"~
		Error struct {
			Code string ~json:"code"~
		} ~json:"error"~
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	if recorder.Code != http.StatusOK {
		return recorder.Code, body.Error.Code
	}
	return recorder.Code, body.Org
}

func tenantTestLastUsed(t *testing.T, db *gorm.DB, orgID string) *time.Time {
	t.Helper()
	var member models.OrganizationMember
	require.NoError(t, db.Where("user_id = ? AND organization_id = ?", tenantTestUser, orgID).
		First(&member).Error)
	return member.LastUsedAt
}

// A client that has stored nothing still gets an organization.
func TestNamingNoOrganizationStillResolvesOne(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	status, org := tenantTestScope(t, router, "/api/probe", "")

	require.Equal(t, http.StatusOK, status)
	require.NotEmpty(t, org, "a member of two organizations who named none was scoped to nothing")
	require.Equal(t, tenantTestAlpha, org, "the older membership wins before anything has been chosen")
}

// A fallback that moves between two identical requests looks like the data
// moved, which is harder to diagnose than picking the wrong one.
func TestTheHeaderlessAnswerIsTheSameEveryTime(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	_, first := tenantTestScope(t, router, "/api/probe", "")
	for attempt := 0; attempt < 4; attempt++ {
		_, again := tenantTestScope(t, router, "/api/probe", "")
		require.Equal(t, first, again, "the headerless answer changed between identical requests")
	}
}

func TestAnExplicitChoiceSticksForLaterHeaderlessRequests(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	_, picked := tenantTestScope(t, router, "/api/probe", tenantTestBeta)
	require.Equal(t, tenantTestBeta, picked)
	require.NotNil(t, tenantTestLastUsed(t, db, tenantTestBeta), "an explicit choice was not recorded")

	_, afterwards := tenantTestScope(t, router, "/api/probe", "")
	require.Equal(t, tenantTestBeta, afterwards, "the choice did not survive into the next request")
}

// Opening another organization's settings is reading it, not switching to it.
func TestAnOrganizationRouteDoesNotMoveTheWorkingOrganization(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	_, picked := tenantTestScope(t, router, "/api/probe", tenantTestAlpha)
	require.Equal(t, tenantTestAlpha, picked)

	status, viewed := tenantTestScope(t, router, "/api/organizations/"+tenantTestBeta, "")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, tenantTestBeta, viewed, "the route id should scope the request that named it")

	_, afterwards := tenantTestScope(t, router, "/api/probe", "")
	require.Equal(t, tenantTestAlpha, afterwards, "reading one organization moved where the next request lands")
	require.Nil(t, tenantTestLastUsed(t, db, tenantTestBeta), "a route id was recorded as a deliberate switch")
}

// Writing on every request would turn every read into a read and a write.
func TestStampingTheWorkingOrganizationIsDebounced(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	tenantTestScope(t, router, "/api/probe", tenantTestBeta)
	first := tenantTestLastUsed(t, db, tenantTestBeta)
	require.NotNil(t, first)

	tenantTestScope(t, router, "/api/probe", tenantTestBeta)
	second := tenantTestLastUsed(t, db, tenantTestBeta)
	require.NotNil(t, second)
	require.True(t, first.Equal(*second), "the same choice sent twice was written twice")
}

// The two 404s mean opposite things and the client acts differently on each:
// a stale header is forgotten and the request replayed, a missing record is
// shown as missing.
func TestAStaleHeaderIsNamedAsStale(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	status, code := tenantTestScope(t, router, "/api/probe", "org-from-another-project")
	require.Equal(t, http.StatusNotFound, status)
	require.Equal(t, "ORGANIZATION_SCOPE_STALE", code)

	status, code = tenantTestScope(t, router, "/api/organizations/org-does-not-exist", "")
	require.Equal(t, http.StatusNotFound, status)
	require.Equal(t, "NOT_FOUND", code, "an organization named in a route is a missing record, not a stale client")
}

// Every route guard in every client probes /auth/me. Letting a saved
// organization decide whether it answers reported the reader as signed out
// everywhere at once.
func TestWhoYouAreIsNotOrganizationScoped(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	status, _ := tenantTestScope(t, router, "/api/auth/me", "org-from-another-project")
	require.Equal(t, http.StatusOK, status, "a stale header made /auth/me report the reader as signed out")
}

func TestARevokedMembershipFallsBackInsteadOfFailing(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	tenantTestScope(t, router, "/api/probe", tenantTestBeta)
	require.NoError(t, db.Where("user_id = ? AND organization_id = ?", tenantTestUser, tenantTestBeta).
		Delete(&models.OrganizationMember{}).Error)

	status, org := tenantTestScope(t, router, "/api/probe", "")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, tenantTestAlpha, org, "losing the last-used organization should fall back, not fail")
}

// A suspended organization is not somewhere to land.
func TestASuspendedOrganizationIsNotResolved(t *testing.T) {
	db := tenantTestDB(t)
	tenantTestTwoOrgs(t, db)
	router := tenantTestRouter(db)

	require.NoError(t, db.Model(&models.Organization{}).Where("id = ?", tenantTestAlpha).
		Update("active", false).Error)

	status, org := tenantTestScope(t, router, "/api/probe", "")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, tenantTestBeta, org, "a suspended organization was still resolved")
}
`
	return strings.ReplaceAll(strings.ReplaceAll(src, "~", "`"), "{{MODULE}}", ctx.Module)
}
