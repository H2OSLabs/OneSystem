package handlers

import (
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/policy"
)

// policyUUIDRE validates that the supplied user identifier is a canonical UUID.
// AccessBinding.Subject.Name is always a OneAuth UUID; non-UUID inputs are rejected
// to prevent silent mismatches with stored bindings.
var policyUUIDRE = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type PolicyHandler struct {
	engine *policy.Engine
}

func NewPolicyHandler(engine *policy.Engine) *PolicyHandler {
	return &PolicyHandler{engine: engine}
}

// EvaluateRequest requires the OneAuth UUID of the user whose roles are being evaluated.
// Usernames, emails, and phone numbers are NOT accepted.
type EvaluateRequest struct {
	// UserUUID must be the OneAuth UUID (OIDC sub claim), e.g. "550e8400-e29b-41d4-a716-446655440000".
	UserUUID string `json:"user_uuid" binding:"required"`
}

type EvaluateResponse struct {
	Roles []string `json:"roles"`
}

// Evaluate handles POST /api/internal/policy/evaluate
// Returns the Teleport role names the user is entitled to via AccessBinding rules.
func (h *PolicyHandler) Evaluate(c *gin.Context) {
	var req EvaluateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_uuid field required"})
		return
	}

	if !policyUUIDRE.MatchString(req.UserUUID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_uuid must be a valid OneAuth UUID (e.g. 550e8400-e29b-41d4-a716-446655440000)"})
		return
	}

	roles, err := h.engine.EvaluateRoles(req.UserUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, EvaluateResponse{Roles: roles})
}
