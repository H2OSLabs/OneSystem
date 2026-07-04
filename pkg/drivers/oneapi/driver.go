package oneapi

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/models"
)

// Config holds OneAPI driver configuration.
type Config struct {
	BaseURL         string
	AdminToken      string
	DefaultPassword string  // default password for auto-created OneAPI users
	QuotaPerUnit    float64 // quota units per 1 USD (default: 500000)
}

// LoadConfigFromEnv loads OneAPI driver config from environment variables.
func LoadConfigFromEnv() Config {
	cfg := Config{
		BaseURL:         os.Getenv("ONEAPI_BASE_URL"),
		AdminToken:      os.Getenv("ONEAPI_ADMIN_TOKEN"),
		DefaultPassword: os.Getenv("ONEAPI_DEFAULT_USER_PASSWORD"),
		QuotaPerUnit:    500000,
	}
	if cfg.DefaultPassword == "" {
		cfg.DefaultPassword = "oneapi@2024"
	}
	if v := os.Getenv("ONEAPI_QUOTA_PER_UNIT"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.QuotaPerUnit = f
		}
	}
	return cfg
}

// Driver implements the drivers.Driver interface for OneAPI.
type Driver struct {
	client *Client
	config Config
}

// New creates a new OneAPI driver.
func New(cfg Config) *Driver {
	return &Driver{
		client: NewClient(cfg.BaseURL, cfg.AdminToken),
		config: cfg,
	}
}

// Name returns the driver name.
func (d *Driver) Name() string { return "oneapi" }

// Reconcile ensures the external OneAPI state matches the resource spec.
func (d *Driver) Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	provider, _ := resource.Spec["provider"].(string)
	if provider != "oneapi" {
		return resource, false, nil
	}

	switch resource.Kind {
	case "AIChannel":
		return d.reconcileChannel(ctx, resource)
	case "AIToken":
		return d.reconcileToken(ctx, resource)
	case "AIQuota":
		return d.reconcileQuota(ctx, resource)
	default:
		return resource, false, nil
	}
}

// Delete cleans up external OneAPI resources.
func (d *Driver) Delete(ctx context.Context, resource *models.Resource) error {
	provider, _ := resource.Spec["provider"].(string)
	if provider != "oneapi" {
		return nil
	}

	switch resource.Kind {
	case "AIChannel":
		return d.deleteChannel(ctx, resource)
	case "AIToken":
		return d.deleteToken(ctx, resource)
	default:
		return nil
	}
}

// Ensure interface compliance.
var _ drivers.Driver = (*Driver)(nil)
var _ drivers.Provider = (*Driver)(nil)

// --- Provider interface (Discovery support) ---

// ListInstances returns all OneAPI channels as discoverable instances.
func (d *Driver) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	channels, err := d.client.ListChannels(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}

	instances := make([]drivers.Instance, 0, len(channels))
	for _, ch := range channels {
		instances = append(instances, d.channelToInstance(ch))
	}
	return instances, nil
}

// GetInstance retrieves a single channel as an instance by OneAPI channel ID.
func (d *Driver) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	chID, err := strconv.Atoi(id)
	if err != nil {
		return nil, fmt.Errorf("invalid channel id %q: %w", id, err)
	}
	ch, err := d.client.GetChannelByID(ctx, chID)
	if err != nil {
		return nil, err
	}
	inst := d.channelToInstance(*ch)
	return &inst, nil
}

// CreateInstance is not used for OneAPI — channels are created via Reconcile.
func (d *Driver) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	return nil, fmt.Errorf("oneapi: CreateInstance not supported, use Reconcile")
}

// DeleteInstance deletes a channel by OneAPI channel ID.
func (d *Driver) DeleteInstance(ctx context.Context, id string) error {
	chID, err := strconv.Atoi(id)
	if err != nil {
		return fmt.Errorf("invalid channel id %q: %w", id, err)
	}
	return d.client.DeleteChannel(ctx, chID)
}

// GetSSHInfo is not applicable for OneAPI.
func (d *Driver) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	return nil, fmt.Errorf("oneapi: SSH not applicable")
}

// channelToInstance maps a OneAPI Channel to a drivers.Instance for discovery.
func (d *Driver) channelToInstance(ch Channel) drivers.Instance {
	status := drivers.InstanceStatusRunning
	switch ch.Status {
	case 1:
		status = drivers.InstanceStatusRunning
	case 2:
		status = drivers.InstanceStatusStopped
	case 3:
		status = drivers.InstanceStatusError
	default:
		status = drivers.InstanceStatusUnknown
	}

	// Build provider-specific spec for resource creation.
	spec := map[string]interface{}{
		"name":    ch.Name,
		"type":    ch.Type,
		"baseURL": ch.BaseURL,
		"key":     ch.Key,
		"balance": ch.Balance,
	}
	if ch.Models != "" {
		spec["models"] = strings.Split(ch.Models, ",")
	}
	if ch.Group != "" {
		spec["groups"] = strings.Split(ch.Group, ",")
	}
	if ch.Priority != 0 {
		spec["priority"] = ch.Priority
	}
	if ch.Weight > 0 {
		spec["weight"] = ch.Weight
	}
	if ch.ModelMapping != "" {
		spec["modelMapping"] = ch.ModelMapping
	}
	if ch.SystemPrompt != "" {
		spec["systemPrompt"] = ch.SystemPrompt
	}

	labels := map[string]string{
		"oneapi-channel-id": strconv.Itoa(ch.ID),
	}

	return drivers.Instance{
		ID:       strconv.Itoa(ch.ID),
		Name:     ch.Name,
		Provider: "oneapi",
		Type:     fmt.Sprintf("channel-type-%d", ch.Type),
		Status:   status,
		Labels:   labels,
		Spec:     spec,
	}
}

// --- Channel reconciliation ---

func (d *Driver) reconcileChannel(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	if resource.Status == nil {
		resource.Status = make(models.JSONB)
	}

	channelID := toInt(resource.Status["oneapiChannelID"])

	// Discovery import: no oneapiChannelID yet, try to find existing channel by name.
	if channelID == 0 {
		name := specStr(resource.Spec, "name")
		if name == "" {
			name, _ = resource.Metadata["name"].(string)
		}
		if name != "" {
			if ch, err := d.client.FindChannelByName(ctx, name); err == nil {
				channelID = ch.ID
				resource.Status["oneapiChannelID"] = ch.ID
				log.Printf("[oneapi-driver] channel linked by name: %s → oneapi_id=%d", name, ch.ID)
			}
		}
	}

	if channelID > 0 {
		// Existing channel — sync status
		ch, err := d.client.GetChannelByID(ctx, channelID)
		if err != nil {
			resource.Status["phase"] = "Error"
			resource.Status["message"] = fmt.Sprintf("failed to get channel: %v", err)
			return resource, true, nil
		}

		// Push spec changes to OneAPI if needed
		if d.channelNeedsUpdate(resource.Spec, ch) {
			patch := d.buildChannelPatch(resource.Spec, ch)
			if err := d.client.UpdateChannel(ctx, patch); err != nil {
				resource.Status["phase"] = "Error"
				resource.Status["message"] = fmt.Sprintf("failed to update channel: %v", err)
				return resource, true, nil
			}
		}

		// Sync status from OneAPI
		d.syncChannelStatus(resource, ch)
		return resource, true, nil
	}

	// New channel — create in OneAPI
	req := d.buildCreateChannelReq(resource.Spec)
	ch, err := d.client.CreateChannel(ctx, req)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("failed to create channel: %v", err)
		return resource, true, nil
	}

	resource.Status["oneapiChannelID"] = ch.ID
	resource.Status["phase"] = "Ready"
	resource.Status["balance"] = ch.Balance
	resource.Status["message"] = ""
	log.Printf("[oneapi-driver] channel created: %s (oneapi_id=%d)", resource.Metadata["name"], ch.ID)
	return resource, true, nil
}

func (d *Driver) deleteChannel(ctx context.Context, resource *models.Resource) error {
	channelID := toInt(resource.Status["oneapiChannelID"])
	if channelID <= 0 {
		return nil
	}
	return d.client.DeleteChannel(ctx, channelID)
}

func (d *Driver) channelNeedsUpdate(spec models.JSONB, ch *Channel) bool {
	// Compare key fields
	if specStr(spec, "key") != "" && specStr(spec, "key") != ch.Key {
		return true
	}
	if v := normalizeChannelBaseURL(specStr(spec, "baseURL"), ch.Type); v != "" && v != ch.BaseURL {
		return true
	}
	if specModels := joinStringSlice(spec, "models"); specModels != "" && specModels != ch.Models {
		return true
	}
	if specGroups := joinStringSlice(spec, "groups"); specGroups != "" && specGroups != ch.Group {
		return true
	}
	return false
}

func (d *Driver) buildChannelPatch(spec models.JSONB, ch *Channel) ChannelPatch {
	patch := ChannelPatch{ID: ch.ID}
	if v := specStr(spec, "key"); v != "" {
		patch.Key = v
	}
	if v := normalizeChannelBaseURL(specStr(spec, "baseURL"), ch.Type); v != "" {
		patch.BaseURL = v
	}
	if v := joinStringSlice(spec, "models"); v != "" {
		patch.Models = v
	}
	if v := joinStringSlice(spec, "groups"); v != "" {
		patch.Group = v
	}
	if v := specInt(spec, "weight"); v > 0 {
		patch.Weight = uint(v)
	}
	if v := specInt(spec, "priority"); v > 0 {
		patch.Priority = int64(v)
	}
	return patch
}

// normalizeChannelBaseURL canonicalises baseURL before writing to OneAPI.
// OneAPI's relay for type=1 (OpenAI) does plain string concat with the
// inbound `/v1/...` path, so a `/v1` suffix in base_url produces `/v1/v1/...`
// upstream. Strip it (and trailing slashes) defensively so the UI accepts
// either form (`https://api.openai.com` or `https://api.openai.com/v1`).
func normalizeChannelBaseURL(s string, channelType int) string {
	s = strings.TrimRight(s, "/")
	if channelType == 1 { // OpenAI — base must NOT include /v1
		s = strings.TrimSuffix(s, "/v1")
		s = strings.TrimRight(s, "/")
	}
	return s
}

func (d *Driver) buildCreateChannelReq(spec models.JSONB) CreateChannelReq {
	channelType := specInt(spec, "type")
	req := CreateChannelReq{
		Type:    channelType,
		Name:    specStr(spec, "name"),
		Key:     specStr(spec, "key"),
		BaseURL: normalizeChannelBaseURL(specStr(spec, "baseURL"), channelType),
		Models:  joinStringSlice(spec, "models"),
		Group:   joinStringSlice(spec, "groups"),
		Status:  1, // enabled
	}
	if v := specInt(spec, "weight"); v > 0 {
		req.Weight = uint(v)
	}
	if v := specInt(spec, "priority"); v > 0 {
		req.Priority = int64(v)
	}
	if v := specFloat(spec, "balance"); v > 0 {
		req.Balance = v
	}
	if v := specStr(spec, "modelMapping"); v != "" {
		req.ModelMapping = v
	}
	if v := specStr(spec, "systemPrompt"); v != "" {
		req.SystemPrompt = v
	}
	return req
}

func (d *Driver) syncChannelStatus(resource *models.Resource, ch *Channel) {
	resource.Status["phase"] = channelPhase(ch.Status)
	resource.Status["balance"] = ch.Balance
	resource.Status["usedQuota"] = ch.ID // placeholder — OneAPI doesn't expose per-channel usedQuota easily
	resource.Status["message"] = ""
	resource.Status["lastSyncAt"] = time.Now().Format(time.RFC3339)
}

// --- Token reconciliation ---

func (d *Driver) reconcileToken(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	if resource.Status == nil {
		resource.Status = make(models.JSONB)
	}

	tokenID := toInt(resource.Status["oneapiTokenID"])

	if tokenID > 0 {
		// Existing token — sync status
		userID := toInt(resource.Status["oneapiUserID"])
		userBearer, err := d.client.GetUserAccessToken(ctx, userID)
		if err != nil {
			resource.Status["phase"] = "Error"
			resource.Status["message"] = fmt.Sprintf("failed to get user token: %v", err)
			return resource, true, nil
		}

		token, err := d.client.GetTokenByID(ctx, userBearer, tokenID)
		if err != nil {
			resource.Status["phase"] = "Error"
			resource.Status["message"] = fmt.Sprintf("failed to get token: %v", err)
			return resource, true, nil
		}

		// Detect spec.quota change (recharge)
		specQuota := specFloat(resource.Spec, "quota")
		totalQuota := float64(token.RemainQuota + token.UsedQuota)
		if specQuota > 0 && specQuota != totalQuota {
			delta := int64(specQuota) - int64(totalQuota)
			newRemain := token.RemainQuota + delta
			if newRemain < 0 {
				newRemain = 0
			}
			patch := TokenPatch{
				Name:           token.Name,
				RemainQuota:    newRemain,
				ExpiredTime:    token.ExpiredTime,
				UnlimitedQuota: token.UnlimitedQuota,
				Models:         token.Models,
				Status:         token.Status,
			}
			if err := d.client.UpdateToken(ctx, userBearer, patch); err != nil {
				resource.Status["message"] = fmt.Sprintf("recharge failed: %v", err)
			} else {
				log.Printf("[oneapi-driver] token recharged: delta=%d for %s", delta, resource.Metadata["name"])
			}
		}

		// Sync status
		d.syncTokenStatus(resource, token)
		return resource, true, nil
	}

	// New token — create
	return d.createToken(ctx, resource)
}

func (d *Driver) createToken(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	mode := specStr(resource.Spec, "mode")
	userRef := specStr(resource.Spec, "userRef")
	if userRef == "" {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = "spec.userRef is required"
		return resource, true, nil
	}

	// 1. Ensure OneAPI user exists
	user, err := d.client.EnsureUser(ctx, userRef, d.config.DefaultPassword)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("user creation failed: %v", err)
		return resource, true, nil
	}

	// Get user's access token for token API calls
	userBearer, err := d.client.GetUserAccessToken(ctx, user.ID)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("failed to get user access token: %v", err)
		return resource, true, nil
	}

	switch mode {
	case "single":
		return d.createSingleToken(ctx, resource, user, userBearer)
	case "multi":
		return d.createMultiToken(ctx, resource, user, userBearer)
	default:
		// Default to single if channelRef is set, otherwise multi
		if specStr(resource.Spec, "channelRef") != "" {
			return d.createSingleToken(ctx, resource, user, userBearer)
		}
		return d.createMultiToken(ctx, resource, user, userBearer)
	}
}

func (d *Driver) createSingleToken(ctx context.Context, resource *models.Resource, user *User, userBearer string) (*models.Resource, bool, error) {
	channelRef := specStr(resource.Spec, "channelRef")
	if channelRef == "" {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = "spec.channelRef is required for single mode"
		return resource, true, nil
	}

	// Find the channel by name in OneAPI
	ch, err := d.client.FindChannelByName(ctx, channelRef)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("channel %q not found: %v", channelRef, err)
		return resource, true, nil
	}

	// Set exclusive group
	exclusiveGroup := fmt.Sprintf("g-%d", ch.ID)
	if err := d.client.UpdateUserGroup(ctx, user.ID, exclusiveGroup); err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("group update failed: %v", err)
		return resource, true, nil
	}

	// Build token request
	quota := int64(specFloat(resource.Spec, "quota"))
	expiredAt := parseExpiredAt(specStr(resource.Spec, "expiredAt"))
	resourceName, _ := resource.Metadata["name"].(string)

	tokenName := fmt.Sprintf("chan:%d|%s|s", ch.ID, resourceName)
	if len(tokenName) > 30 {
		tokenName = tokenName[:30]
	}
	tokenReq := CreateTokenReq{
		Name:           tokenName,
		RemainQuota:    quota,
		ExpiredTime:    expiredAt,
		UnlimitedQuota: specBool(resource.Spec, "unlimitedQuota"),
		Models:         joinStringSlice(resource.Spec, "models"),
	}

	token, err := d.client.CreateToken(ctx, userBearer, tokenReq)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("token creation failed: %v", err)
		return resource, true, nil
	}

	// Deduct channel balance
	if quota > 0 && d.config.QuotaPerUnit > 0 {
		deltaUSD := float64(quota) / d.config.QuotaPerUnit
		if err := d.client.AddChannelBalance(ctx, ch.ID, -deltaUSD); err != nil {
			resource.Status["message"] = fmt.Sprintf("token created but balance deduction failed: %v", err)
		}
	}

	resource.Status["oneapiTokenID"] = token.ID
	resource.Status["oneapiUserID"] = user.ID
	resource.Status["oneapiChannelID"] = ch.ID
	resource.Status["tokenKey"] = token.ExportKey()
	resource.Status["remainQuota"] = token.RemainQuota
	resource.Status["usedQuota"] = int64(0)
	resource.Status["phase"] = "Active"
	log.Printf("[oneapi-driver] single token created: %s (oneapi_token_id=%d, channel=%d)", resourceName, token.ID, ch.ID)
	return resource, true, nil
}

func (d *Driver) createMultiToken(ctx context.Context, resource *models.Resource, user *User, userBearer string) (*models.Resource, bool, error) {
	group := specStr(resource.Spec, "group")
	if group == "" {
		group = "default"
	}

	// Set user group
	if err := d.client.UpdateUserGroup(ctx, user.ID, group); err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("group update failed: %v", err)
		return resource, true, nil
	}

	quota := int64(specFloat(resource.Spec, "quota"))
	unlimited := specBool(resource.Spec, "unlimitedQuota")
	if quota == 0 && !unlimited {
		// Default: unlimited for multi mode
		unlimited = true
		quota = 500000000
	}

	expiredAt := parseExpiredAt(specStr(resource.Spec, "expiredAt"))
	if expiredAt == 0 {
		expiredAt = -1 // never expires
	}

	resourceName, _ := resource.Metadata["name"].(string)
	tokenName := fmt.Sprintf("m|%s|mc", resourceName)
	if len(tokenName) > 30 {
		tokenName = tokenName[:30]
	}
	tokenReq := CreateTokenReq{
		Name:           tokenName,
		RemainQuota:    quota,
		ExpiredTime:    expiredAt,
		UnlimitedQuota: unlimited,
		Models:         joinStringSlice(resource.Spec, "models"),
	}

	token, err := d.client.CreateToken(ctx, userBearer, tokenReq)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("token creation failed: %v", err)
		return resource, true, nil
	}

	resource.Status["oneapiTokenID"] = token.ID
	resource.Status["oneapiUserID"] = user.ID
	resource.Status["tokenKey"] = token.ExportKey()
	resource.Status["remainQuota"] = token.RemainQuota
	resource.Status["unlimitedQuota"] = token.UnlimitedQuota
	resource.Status["usedQuota"] = int64(0)
	resource.Status["phase"] = "Active"
	log.Printf("[oneapi-driver] multi token created: %s (oneapi_token_id=%d, group=%s)", resourceName, token.ID, group)
	return resource, true, nil
}

func (d *Driver) deleteToken(ctx context.Context, resource *models.Resource) error {
	tokenID := toInt(resource.Status["oneapiTokenID"])
	userID := toInt(resource.Status["oneapiUserID"])
	if tokenID <= 0 || userID <= 0 {
		return nil
	}

	userBearer, err := d.client.GetUserAccessToken(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user access token: %w", err)
	}

	// Before deleting, refund remaining quota to channel if single mode
	if channelID := toInt(resource.Status["oneapiChannelID"]); channelID > 0 {
		token, err := d.client.GetTokenByID(ctx, userBearer, tokenID)
		if err == nil && token.RemainQuota > 0 && d.config.QuotaPerUnit > 0 {
			refundUSD := float64(token.RemainQuota) / d.config.QuotaPerUnit
			if err := d.client.AddChannelBalance(ctx, channelID, refundUSD); err != nil {
				log.Printf("[oneapi-driver] refund warning for token %d: %v", tokenID, err)
			} else {
				log.Printf("[oneapi-driver] refunded %.4f USD for token %d", refundUSD, tokenID)
			}
		}
	}

	return d.client.DeleteToken(ctx, userBearer, tokenID)
}

func (d *Driver) syncTokenStatus(resource *models.Resource, token *Token) {
	resource.Status["remainQuota"] = token.RemainQuota
	resource.Status["usedQuota"] = token.UsedQuota
	resource.Status["phase"] = tokenPhase(token)
	resource.Status["lastSyncAt"] = time.Now().Format(time.RFC3339)
	resource.Status["message"] = ""
}

// --- AIQuota reconciliation ---

func (d *Driver) reconcileQuota(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	if resource.Status == nil {
		resource.Status = make(models.JSONB)
	}

	channelRef := specStr(resource.Spec, "channelRef")
	if channelRef == "" {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = "spec.channelRef is required"
		return resource, true, nil
	}

	// Find channel and sync balance
	ch, err := d.client.FindChannelByName(ctx, channelRef)
	if err != nil {
		resource.Status["phase"] = "Error"
		resource.Status["message"] = fmt.Sprintf("channel %q not found: %v", channelRef, err)
		return resource, true, nil
	}

	// Sync capacity from channel balance
	capacity := make(map[string]interface{})
	if existing, ok := resource.Spec["capacity"].(map[string]interface{}); ok {
		for k, v := range existing {
			capacity[k] = v
		}
	}
	capacity["available"] = ch.Balance
	resource.Spec["capacity"] = capacity

	threshold := specFloat(resource.Spec, "alertThreshold")
	phase := "Normal"
	if ch.Balance <= 0 {
		phase = "Exhausted"
	} else if threshold > 0 && ch.Balance <= threshold {
		phase = "Low"
	}

	resource.Status["phase"] = phase
	resource.Status["channelBalance"] = ch.Balance
	resource.Status["oneapiChannelID"] = ch.ID
	resource.Status["lastSyncAt"] = time.Now().Format(time.RFC3339)
	resource.Status["message"] = ""
	return resource, true, nil
}

// --- Helpers ---

func toInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func specStr(spec models.JSONB, key string) string {
	if spec == nil {
		return ""
	}
	s, _ := spec[key].(string)
	return s
}

func specInt(spec models.JSONB, key string) int {
	if spec == nil {
		return 0
	}
	return toInt(spec[key])
}

func specFloat(spec models.JSONB, key string) float64 {
	if spec == nil {
		return 0
	}
	switch n := spec[key].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

func specBool(spec models.JSONB, key string) bool {
	if spec == nil {
		return false
	}
	b, _ := spec[key].(bool)
	return b
}

func joinStringSlice(spec models.JSONB, key string) string {
	if spec == nil {
		return ""
	}
	switch v := spec[key].(type) {
	case string:
		return v
	case []interface{}:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(v, ",")
	}
	return ""
}

func channelPhase(status int) string {
	switch status {
	case 1:
		return "Ready"
	case 2:
		return "Disabled"
	case 3:
		return "Degraded"
	default:
		return "Unknown"
	}
}

func tokenPhase(t *Token) string {
	switch t.Status {
	case 1:
		return "Active"
	case 2:
		return "Disabled"
	case 3:
		return "Expired"
	case 4:
		return "Exhausted"
	default:
		return "Unknown"
	}
}

func parseExpiredAt(s string) int64 {
	if s == "" {
		return -1
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return -1
	}
	return t.Unix()
}
