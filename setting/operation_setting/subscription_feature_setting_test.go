package operation_setting

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func setAccessPoliciesForTest(t *testing.T, policies map[string]string) {
	t.Helper()
	original := subscriptionFeatureSetting.AccessPolicies
	subscriptionFeatureSetting.AccessPolicies = policies
	t.Cleanup(func() { subscriptionFeatureSetting.AccessPolicies = original })
}

func TestIsSubscriptionFeatureFreeDefaultsDifferByKind(t *testing.T) {
	setAccessPoliciesForTest(t, map[string]string{
		"roundtable":       SubscriptionFeaturePolicyFree,
		"plugin:p-free":    SubscriptionFeaturePolicyFree,
		"plugin:p-paid":    SubscriptionFeaturePolicySubscription,
		"plugin:p-garbage": "whatever",
	})

	assert.True(t, IsSubscriptionFeatureFree("roundtable"))
	assert.False(t, IsSubscriptionFeatureFree("wechat_bridge"), "builtin default requires subscription")
	assert.True(t, IsSubscriptionFeatureFree("plugin:unconfigured"), "plugin default is open")
	assert.True(t, IsSubscriptionFeatureFree("plugin:p-free"))
	assert.False(t, IsSubscriptionFeatureFree("plugin:p-paid"))
	assert.True(t, IsSubscriptionFeatureFree("plugin:p-garbage"), "only subscription restricts a plugin")
}

func TestRestrictedPluginFeatureKeys(t *testing.T) {
	setAccessPoliciesForTest(t, map[string]string{
		"wechat_bridge": SubscriptionFeaturePolicySubscription,
		"plugin:a.b-c":  SubscriptionFeaturePolicySubscription,
		"plugin:p-free": SubscriptionFeaturePolicyFree,
		"roundtable":    SubscriptionFeaturePolicyFree,
	})

	assert.Equal(t, []string{"plugin:a.b-c"}, RestrictedPluginFeatureKeys())
}

func TestValidateSubscriptionFeatureAccessPolicies(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"production value", `{"roundtable":"free"}`, false},
		{"empty object", `{}`, false},
		{"builtin and plugins", `{"wechat_bridge":"subscription","plugin:lawyer-wk":"subscription","plugin:a.b-c":"free"}`, false},
		{"unknown key", `{"unknown":"free"}`, true},
		{"plugin prefix only", `{"plugin:":"free"}`, true},
		{"uppercase plugin id", `{"plugin:Lawyer":"free"}`, true},
		{"plugin id with comma", `{"plugin:a,b":"free"}`, true},
		{"plugin id single char", `{"plugin:a":"free"}`, true},
		{"plugin id empty segment", `{"plugin:a..b":"free"}`, true},
		{"plugin id too long", `{"plugin:` + strings.Repeat("a", 65) + `":"free"}`, true},
		{"plugin id max length", `{"plugin:` + strings.Repeat("a", 64) + `":"free"}`, false},
		{"bad value", `{"roundtable":"paid"}`, true},
		{"empty value", `{"plugin:lawyer-wk":""}`, true},
		{"not an object", `["roundtable"]`, true},
		{"non-string value", `{"roundtable":true}`, true},
		{"empty string", ``, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSubscriptionFeatureAccessPolicies(tt.raw)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
