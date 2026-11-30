package operation_setting

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	SubscriptionFeaturePolicySubscription = "subscription"
	SubscriptionFeaturePolicyFree         = "free"

	// PluginFeatureKeyPrefix prefixes the feature key of a desktop plugin: "plugin:<plugin id>".
	PluginFeatureKeyPrefix = "plugin:"
)

// builtinSubscriptionFeatureKeys must match model.SubscriptionFeatureKeys
// (this package cannot import model).
var builtinSubscriptionFeatureKeys = []string{"wechat_bridge", "wechat_article", "roundtable"}

// Mirrors the desktop manifest id rule: dot-separated [a-z0-9][a-z0-9-]* segments, 2-64 bytes.
var pluginIDSegmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

type SubscriptionFeatureSetting struct {
	// AccessPolicies maps a subscription feature key to its access policy.
	// Built-in features: "free" opens the feature to every authenticated user;
	// any other value (default "subscription") requires an active subscription
	// whose plan contains the feature key.
	// "plugin:<id>" features are the opposite: only "subscription" restricts
	// them, "free" or no entry means open.
	AccessPolicies map[string]string `json:"access_policies"`
}

var subscriptionFeatureSetting = SubscriptionFeatureSetting{
	AccessPolicies: map[string]string{},
}

func init() {
	config.GlobalConfig.Register("subscription_feature_setting", &subscriptionFeatureSetting)
}

func GetSubscriptionFeatureSetting() *SubscriptionFeatureSetting {
	return &subscriptionFeatureSetting
}

func IsPluginFeatureKey(featureKey string) bool {
	return strings.HasPrefix(featureKey, PluginFeatureKeyPrefix)
}

func IsValidPluginID(id string) bool {
	if len(id) < 2 || len(id) > 64 {
		return false
	}
	for _, segment := range strings.Split(id, ".") {
		if !pluginIDSegmentPattern.MatchString(segment) {
			return false
		}
	}
	return true
}

func IsValidPluginFeatureKey(featureKey string) bool {
	return IsPluginFeatureKey(featureKey) && IsValidPluginID(strings.TrimPrefix(featureKey, PluginFeatureKeyPrefix))
}

func IsSubscriptionFeatureFree(featureKey string) bool {
	policy := subscriptionFeatureSetting.AccessPolicies[featureKey]
	if IsPluginFeatureKey(featureKey) {
		return policy != SubscriptionFeaturePolicySubscription
	}
	return policy == SubscriptionFeaturePolicyFree
}

// RestrictedPluginFeatureKeys returns the plugin feature keys whose policy is "subscription".
func RestrictedPluginFeatureKeys() []string {
	// The map is replaced wholesale on config reload, never mutated in place,
	// so iterating the snapshot is safe.
	policies := subscriptionFeatureSetting.AccessPolicies
	keys := make([]string, 0)
	for key, policy := range policies {
		if IsPluginFeatureKey(key) && policy == SubscriptionFeaturePolicySubscription {
			keys = append(keys, key)
		}
	}
	return keys
}

// ValidateSubscriptionFeatureAccessPolicies checks the raw JSON of the
// access_policies option: keys must be built-in or valid plugin feature keys,
// values must be "free" or "subscription".
func ValidateSubscriptionFeatureAccessPolicies(raw string) error {
	var policies map[string]string
	if err := common.UnmarshalJsonStr(raw, &policies); err != nil {
		return fmt.Errorf("功能访问策略必须是 JSON 对象，且值为字符串: %w", err)
	}
	for key, policy := range policies {
		isBuiltin := false
		for _, builtin := range builtinSubscriptionFeatureKeys {
			if key == builtin {
				isBuiltin = true
				break
			}
		}
		if !isBuiltin && !IsValidPluginFeatureKey(key) {
			return fmt.Errorf("功能标识不合法: %q", key)
		}
		if policy != SubscriptionFeaturePolicyFree && policy != SubscriptionFeaturePolicySubscription {
			return fmt.Errorf("功能 %q 的策略值不合法: %q", key, policy)
		}
	}
	return nil
}
