package oneapi

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// integrationDriver returns a live Driver, or skips the test if env vars are missing.
func integrationDriver(t *testing.T) *Driver {
	t.Helper()
	baseURL := os.Getenv("ONEAPI_BASE_URL")
	token := os.Getenv("ONEAPI_ADMIN_TOKEN")
	if baseURL == "" || token == "" {
		t.Skip("skipping OneAPI integration test (ONEAPI_BASE_URL / ONEAPI_ADMIN_TOKEN not set)")
	}
	return New(Config{
		BaseURL:         baseURL,
		AdminToken:      token,
		DefaultPassword: "test@oneapi2024",
		QuotaPerUnit:    500000,
	})
}

func testCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

// uniqueName returns a test-scoped name that won't collide with production data.
func uniqueName(prefix string) string {
	return fmt.Sprintf("%s-test-%d", prefix, time.Now().UnixMilli()%100000)
}

// makeChannelResource builds a minimal AIChannel resource for testing.
func makeChannelResource(name string) *models.Resource {
	return &models.Resource{
		APIVersion: "v1",
		Kind:       "AIChannel",
		Metadata: models.JSONB{
			"name":      name,
			"namespace": "test",
			"owner":     "integration-test",
		},
		Spec: models.JSONB{
			"provider": "oneapi",
			"name":     name,
			"type":     1, // OpenAI
			"key":      "sk-test-placeholder-key",
			"baseURL":  "https://api.openai.com",
			"models":   []interface{}{"gpt-4o-mini"},
			"groups":   []interface{}{"default"},
			"priority": 10,
			"weight":   10,
		},
		Status: models.JSONB{},
	}
}

// --- Channel CRUD ---

func TestIntegration_Channel_CreateAndDelete(t *testing.T) {
	d := integrationDriver(t)
	name := uniqueName("aic")

	res := makeChannelResource(name)

	ctx, cancel := testCtx()
	defer cancel()

	// Create
	out, changed, err := d.Reconcile(ctx, res)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "Ready", out.Status["phase"])
	channelID := toInt(out.Status["oneapiChannelID"])
	require.Greater(t, channelID, 0, "oneapiChannelID should be set after create")
	t.Logf("created channel: %s (oneapi_id=%d)", name, channelID)

	// Cleanup — always delete from OneAPI
	t.Cleanup(func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := d.client.DeleteChannel(cleanCtx, channelID); err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	})

	// Reconcile again — idempotent, should sync status
	out2, _, err := d.Reconcile(ctx, out)
	require.NoError(t, err)
	assert.Equal(t, "Ready", out2.Status["phase"])
	assert.Equal(t, channelID, toInt(out2.Status["oneapiChannelID"]), "channelID must be stable")

	// Delete via driver
	err = d.Delete(ctx, out)
	require.NoError(t, err)
	t.Logf("deleted channel: %s (oneapi_id=%d)", name, channelID)
}

func TestIntegration_Channel_Update(t *testing.T) {
	d := integrationDriver(t)
	name := uniqueName("aic-upd")
	res := makeChannelResource(name)

	ctx, cancel := testCtx()
	defer cancel()

	out, _, err := d.Reconcile(ctx, res)
	require.NoError(t, err)
	channelID := toInt(out.Status["oneapiChannelID"])
	require.Greater(t, channelID, 0)

	t.Cleanup(func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = d.client.DeleteChannel(cleanCtx, channelID)
	})

	// Mutate spec — change priority and add a model
	out.Spec["priority"] = 99
	out.Spec["models"] = []interface{}{"gpt-4o-mini", "gpt-4o"}

	out2, changed, err := d.Reconcile(ctx, out)
	require.NoError(t, err)
	assert.True(t, changed)

	// Verify update was pushed to OneAPI
	ch, err := d.client.GetChannelByID(ctx, channelID)
	require.NoError(t, err)
	assert.Equal(t, int64(99), ch.Priority, "priority should be updated in OneAPI")
	assert.Contains(t, ch.Models, "gpt-4o", "models should be updated in OneAPI")
	_ = out2
}

// --- Discovery ---

func TestIntegration_Discovery_ListInstances(t *testing.T) {
	d := integrationDriver(t)

	ctx, cancel := testCtx()
	defer cancel()

	instances, err := d.ListInstances(ctx)
	require.NoError(t, err)
	t.Logf("discovered %d channels from OneAPI", len(instances))

	for _, inst := range instances {
		assert.Equal(t, "oneapi", inst.Provider)
		assert.NotEmpty(t, inst.ID)
		assert.NotEmpty(t, inst.Name)
		assert.NotEmpty(t, inst.Labels["oneapi-channel-id"])
		assert.Equal(t, inst.ID, inst.Labels["oneapi-channel-id"])
		assert.NotNil(t, inst.Spec)
		assert.Equal(t, inst.Name, inst.Spec["name"])
	}
}

func TestIntegration_Discovery_GetInstance(t *testing.T) {
	d := integrationDriver(t)

	ctx, cancel := testCtx()
	defer cancel()

	// List to grab a real ID
	instances, err := d.ListInstances(ctx)
	require.NoError(t, err)
	if len(instances) == 0 {
		t.Skip("no channels in OneAPI to test GetInstance")
	}

	first := instances[0]
	inst, err := d.GetInstance(ctx, first.ID)
	require.NoError(t, err)
	assert.Equal(t, first.ID, inst.ID)
	assert.Equal(t, first.Name, inst.Name)
}

func TestIntegration_Discovery_ChannelToInstance_Fields(t *testing.T) {
	d := integrationDriver(t)
	name := uniqueName("aic-map")
	res := makeChannelResource(name)
	res.Spec["groups"] = []interface{}{"default", "premium"}
	res.Spec["weight"] = 5

	ctx, cancel := testCtx()
	defer cancel()

	out, _, err := d.Reconcile(ctx, res)
	require.NoError(t, err)
	channelID := toInt(out.Status["oneapiChannelID"])
	require.Greater(t, channelID, 0)

	t.Cleanup(func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = d.client.DeleteChannel(cleanCtx, channelID)
	})

	inst, err := d.GetInstance(ctx, strconv.Itoa(channelID))
	require.NoError(t, err)

	assert.Equal(t, "oneapi", inst.Provider)
	assert.Equal(t, strconv.Itoa(channelID), inst.Labels["oneapi-channel-id"])
	assert.Equal(t, name, inst.Spec["name"])

	// models should be a slice
	modelsRaw, ok := inst.Spec["models"]
	assert.True(t, ok, "spec.models should be present")
	models, ok := modelsRaw.([]string)
	assert.True(t, ok, "spec.models should be []string")
	assert.Contains(t, models, "gpt-4o-mini")
}

// --- Name-based linking (Discovery import) ---

func TestIntegration_Channel_NameLinking(t *testing.T) {
	d := integrationDriver(t)
	name := uniqueName("aic-link")

	ctx, cancel := testCtx()
	defer cancel()

	// Step 1: create channel directly in OneAPI (simulates pre-existing channel)
	req := CreateChannelReq{
		Type:    1,
		Name:    name,
		Key:     "sk-test-link-key",
		BaseURL: "https://api.openai.com/v1",
		Models:  "gpt-4o-mini",
		Group:   "default",
		Status:  1,
	}
	ch, err := d.client.CreateChannel(ctx, req)
	require.NoError(t, err)
	t.Logf("pre-created channel in OneAPI: %s (id=%d)", name, ch.ID)

	t.Cleanup(func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = d.client.DeleteChannel(cleanCtx, ch.ID)
	})

	// Step 2: reconcile a resource with same name but NO oneapiChannelID
	res := makeChannelResource(name)
	// status intentionally empty — no oneapiChannelID

	out, changed, err := d.Reconcile(ctx, res)
	require.NoError(t, err)
	assert.True(t, changed)

	linkedID := toInt(out.Status["oneapiChannelID"])
	assert.Equal(t, ch.ID, linkedID, "reconcile should link to existing channel by name, not create new one")
	t.Logf("name-linked: resource %q → oneapi_id=%d", name, linkedID)

	// Verify only one channel with this name exists (no duplicate created)
	found, err := d.client.FindChannelByName(ctx, name)
	require.NoError(t, err)
	assert.Equal(t, ch.ID, found.ID, "should be the original channel, no duplicate")
}

// --- AIToken multi-channel ---

func TestIntegration_Token_MultiChannel(t *testing.T) {
	d := integrationDriver(t)
	name := uniqueName("ait-multi")

	ctx, cancel := testCtx()
	defer cancel()

	res := &models.Resource{
		APIVersion: "v1",
		Kind:       "AIToken",
		Metadata: models.JSONB{
			"name":      name,
			"namespace": "test",
			"owner":     "integration-test",
		},
		Spec: models.JSONB{
			"provider":       "oneapi",
			"userRef":        name + "-user",
			"mode":           "multi",
			"group":          "default",
			"unlimitedQuota": true,
		},
		Status: models.JSONB{},
	}

	out, changed, err := d.Reconcile(ctx, res)
	require.NoError(t, err)
	assert.True(t, changed)
	t.Logf("status: phase=%v message=%v", out.Status["phase"], out.Status["message"])
	assert.Equal(t, "Active", out.Status["phase"])

	tokenID := toInt(out.Status["oneapiTokenID"])
	userID := toInt(out.Status["oneapiUserID"])
	require.Greater(t, tokenID, 0, "oneapiTokenID should be set")
	require.Greater(t, userID, 0, "oneapiUserID should be set")

	tokenKey, _ := out.Status["tokenKey"].(string)
	assert.True(t, len(tokenKey) > 5, "tokenKey should be non-empty")
	t.Logf("created token: %s (id=%d, user=%d, key=%s...)", name, tokenID, userID, tokenKey[:8])

	t.Cleanup(func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = d.Delete(cleanCtx, out)
	})

	// Delete — verify cleanup
	err = d.Delete(ctx, out)
	require.NoError(t, err)
}

// --- Pure unit tests (no integration) ---

func TestNormalizeChannelBaseURL(t *testing.T) {
	cases := []struct {
		name, in string
		typ      int
		want     string
	}{
		{"openai with /v1", "https://api.openai.com/v1", 1, "https://api.openai.com"},
		{"openai with /v1/", "https://api.openai.com/v1/", 1, "https://api.openai.com"},
		{"openai bare", "https://api.openai.com", 1, "https://api.openai.com"},
		{"openai trailing slash", "https://api.openai.com/", 1, "https://api.openai.com"},
		{"openai custom proxy with /v1", "https://ai.ctaigw.cn/v1", 1, "https://ai.ctaigw.cn"},
		{"openai custom proxy bare", "https://ai.ctaigw.cn", 1, "https://ai.ctaigw.cn"},
		{"anthropic — only trim trailing slash", "https://api.anthropic.com/v1", 14, "https://api.anthropic.com/v1"},
		{"empty", "", 1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeChannelBaseURL(c.in, c.typ)
			assert.Equal(t, c.want, got)
		})
	}
}
