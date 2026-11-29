package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSubscriptionEntitlementControllerTestDB(t *testing.T) {
	t.Helper()
	originalDB := model.DB
	originalLogDB := model.LOG_DB
	originalRedisEnabled := common.RedisEnabled
	originalBatchUpdate := common.BatchUpdateEnabled
	originalRechargeNotifyEnabled := operation_setting.RechargeNotifyEnabled

	common.RedisEnabled = false
	common.BatchUpdateEnabled = false
	operation_setting.RechargeNotifyEnabled = false
	gin.SetMode(gin.TestMode)

	dbPath := filepath.Join(t.TempDir(), "subscription-entitlement-controller.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Log{},
		&model.TopUp{},
		&model.SubscriptionPlan{},
		&model.SubscriptionOrder{},
		&model.UserSubscription{},
	))
	model.DB = db
	model.LOG_DB = db

	t.Cleanup(func() {
		model.DB = originalDB
		model.LOG_DB = originalLogDB
		common.RedisEnabled = originalRedisEnabled
		common.BatchUpdateEnabled = originalBatchUpdate
		operation_setting.RechargeNotifyEnabled = originalRechargeNotifyEnabled
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func seedSubscriptionEntitlementUserAndPlan(t *testing.T) (*model.User, *model.SubscriptionPlan) {
	t.Helper()
	user := &model.User{
		Username: "wechat_user",
		Email:    "wechat@example.com",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, model.DB.Create(user).Error)
	plan := &model.SubscriptionPlan{
		Title:         "微信高级功能",
		PriceAmount:   19.9,
		Currency:      "USD",
		DurationUnit:  model.SubscriptionDurationMonth,
		DurationValue: 1,
		Enabled:       true,
		FeatureKeys:   model.SubscriptionFeatureWechatBridge + "," + model.SubscriptionFeatureWechatArticle,
	}
	require.NoError(t, model.DB.Create(plan).Error)
	return user, plan
}

func TestGetEntitlementsSelfReturnsWechatBridgeFeature(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user, plan := seedSubscriptionEntitlementUserAndPlan(t)
	now := common.GetTimestamp()
	require.NoError(t, model.DB.Create(&model.UserSubscription{
		UserId:    user.Id,
		PlanId:    plan.Id,
		StartTime: now - 60,
		EndTime:   now + 3600,
		Status:    "active",
		Source:    "test",
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", user.Id)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/entitlements/self", nil)

	GetEntitlementsSelf(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Features map[string]bool `json:"features"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.True(t, response.Data.Features[model.SubscriptionFeatureWechatBridge])
}

func setSubscriptionFeaturePoliciesForTest(t *testing.T, policies map[string]string) {
	t.Helper()
	setting := operation_setting.GetSubscriptionFeatureSetting()
	original := setting.AccessPolicies
	setting.AccessPolicies = policies
	t.Cleanup(func() {
		setting.AccessPolicies = original
	})
}

func fetchEntitlementFeatures(t *testing.T, userId int) map[string]bool {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", userId)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/entitlements/self", nil)

	GetEntitlementsSelf(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Features map[string]bool `json:"features"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	return response.Data.Features
}

func TestGetEntitlementsSelfIncludesAllFeatureKeysWithoutSubscription(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user, _ := seedSubscriptionEntitlementUserAndPlan(t)
	setSubscriptionFeaturePoliciesForTest(t, map[string]string{})

	features := fetchEntitlementFeatures(t, user.Id)
	for _, featureKey := range model.SubscriptionFeatureKeys {
		require.Contains(t, features, featureKey)
		require.False(t, features[featureKey])
	}
}

func TestGetEntitlementsSelfHonorsFreeAccessPolicy(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user, _ := seedSubscriptionEntitlementUserAndPlan(t)
	setSubscriptionFeaturePoliciesForTest(t, map[string]string{
		model.SubscriptionFeatureRoundtable: operation_setting.SubscriptionFeaturePolicyFree,
	})

	features := fetchEntitlementFeatures(t, user.Id)
	require.True(t, features[model.SubscriptionFeatureRoundtable])
	require.False(t, features[model.SubscriptionFeatureWechatBridge])
}

func subscribeUserToFeatureKeysForTest(t *testing.T, user *model.User, plan *model.SubscriptionPlan, endTime int64) {
	t.Helper()
	require.NoError(t, model.DB.Create(plan).Error)
	require.NoError(t, model.DB.Create(&model.UserSubscription{
		UserId:    user.Id,
		PlanId:    plan.Id,
		StartTime: common.GetTimestamp() - 60,
		EndTime:   endTime,
		Status:    "active",
		Source:    "test",
	}).Error)
}

func TestGetEntitlementsSelfPluginPolicies(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user := &model.User{Username: "plugin_user", Email: "plugin@example.com", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, model.DB.Create(user).Error)
	setSubscriptionFeaturePoliciesForTest(t, map[string]string{
		"plugin:restricted": operation_setting.SubscriptionFeaturePolicySubscription,
		"plugin:owned":      operation_setting.SubscriptionFeaturePolicySubscription,
		"plugin:free-one":   operation_setting.SubscriptionFeaturePolicyFree,
	})

	features := fetchEntitlementFeatures(t, user.Id)
	require.False(t, features["plugin:restricted"])
	require.False(t, features["plugin:owned"])
	require.NotContains(t, features, "plugin:free-one")
	require.NotContains(t, features, "plugin:unconfigured")
	for _, featureKey := range model.SubscriptionFeatureKeys {
		require.Contains(t, features, featureKey)
	}

	subscribeUserToFeatureKeysForTest(t, user, &model.SubscriptionPlan{
		Title: "pro", Currency: "USD", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, Enabled: true,
		FeatureKeys: "plugin:owned,plugin:unlisted.x-y",
	}, common.GetTimestamp()+3600)

	features = fetchEntitlementFeatures(t, user.Id)
	require.True(t, features["plugin:owned"])
	require.False(t, features["plugin:restricted"])
	require.True(t, features["plugin:unlisted.x-y"], "plan key outside the policy still appears")
	require.NotContains(t, features, "plugin:free-one")
}

// An expired subscription no longer vouches for a restricted plugin; the
// desktop client turns that false into "needs activation".
func TestGetEntitlementsSelfExpiredSubscriptionRestrictsPlugin(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user := &model.User{Username: "expired_user", Email: "expired@example.com", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, model.DB.Create(user).Error)
	setSubscriptionFeaturePoliciesForTest(t, map[string]string{
		"plugin:lawyer-wk": operation_setting.SubscriptionFeaturePolicySubscription,
	})
	subscribeUserToFeatureKeysForTest(t, user, &model.SubscriptionPlan{
		Title: "old", Currency: "USD", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, Enabled: true,
		FeatureKeys: "plugin:lawyer-wk",
	}, common.GetTimestamp()-1)

	features := fetchEntitlementFeatures(t, user.Id)
	assert.False(t, features["plugin:lawyer-wk"])
	assert.Contains(t, features, "plugin:lawyer-wk", "restricted plugin must be present so the client can deny it")
}

// The contract sample uses 1795000000, which is already in the past; only the
// expiry differs, so a far-future timestamp keeps the subscription active.
const contractSampleExpiresAt int64 = 4102444800

func TestGetEntitlementsSelfMatchesContractSample(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user := &model.User{Username: "contract_user", Email: "contract@example.com", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, model.DB.Create(user).Error)
	setSubscriptionFeaturePoliciesForTest(t, map[string]string{
		model.SubscriptionFeatureRoundtable: operation_setting.SubscriptionFeaturePolicyFree,
		"plugin:lawyer-wk":                  operation_setting.SubscriptionFeaturePolicySubscription,
		"plugin:lawyer-alpha":               operation_setting.SubscriptionFeaturePolicySubscription,
	})
	subscribeUserToFeatureKeysForTest(t, user, &model.SubscriptionPlan{
		Id: 3, Title: "专业版", Currency: "USD", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, Enabled: true,
		FeatureKeys: "plugin:lawyer-alpha",
	}, contractSampleExpiresAt)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", user.Id)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/entitlements/self", nil)
	GetEntitlementsSelf(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{
	  "success": true,
	  "message": "",
	  "data": {
	    "features": {
	      "wechat_bridge": false,
	      "wechat_article": false,
	      "roundtable": true,
	      "plugin:lawyer-wk": false,
	      "plugin:lawyer-alpha": true
	    },
	    "entitlements": {
	      "plugin:lawyer-alpha": {
	        "feature_key": "plugin:lawyer-alpha",
	        "active": true,
	        "expires_at": `+strconv.FormatInt(contractSampleExpiresAt, 10)+`,
	        "plan_id": 3,
	        "plan_title": "专业版"
	      }
	    }
	  }
	}`, recorder.Body.String())
}

func TestUpdateOptionRejectsInvalidAccessPolicies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{
		`{"key":"subscription_feature_setting.access_policies","value":"{\"plugin:Bad\":\"free\"}"}`,
		`{"key":"subscription_feature_setting.access_policies","value":"{\"roundtable\":\"paid\"}"}`,
		`{"key":"subscription_feature_setting.access_policies","value":"{\"nope\":\"free\"}"}`,
	} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPut, "/api/option/", bytes.NewBufferString(body))
		ctx.Request.Header.Set("Content-Type", "application/json")

		UpdateOption(ctx)

		var response struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
		require.False(t, response.Success, body)
	}
}

func TestRequestWechatBridgeManualSubscriptionCreatesPendingOrder(t *testing.T) {
	confirmPaymentComplianceForTest(t)
	resetManualTopUpSettingsForTest(t)
	setupSubscriptionEntitlementControllerTestDB(t)
	user, plan := seedSubscriptionEntitlementUserAndPlan(t)
	operation_setting.ManualTopUpEnabled = true
	operation_setting.ManualTopUpWechatQRCode = "https://example.com/wechat.png"

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", user.Id)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/entitlements/wechat-bridge/manual-pay",
		bytes.NewBufferString(`{"plan_id":`+strconv.Itoa(plan.Id)+`,"payment_method":"manual_wechat"}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestWechatBridgeManualSubscription(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			TradeNo string `json:"trade_no"`
			QRURL   string `json:"qr_url"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.NotEmpty(t, response.Data.TradeNo)
	require.Equal(t, "https://example.com/wechat.png", response.Data.QRURL)

	order := model.GetSubscriptionOrderByTradeNo(response.Data.TradeNo)
	require.NotNil(t, order)
	require.Equal(t, model.PaymentProviderManualSubscription, order.PaymentProvider)
	require.Equal(t, common.TopUpStatusPending, order.Status)
}

func TestAdminCompleteManualSubscriptionActivatesEntitlement(t *testing.T) {
	setupSubscriptionEntitlementControllerTestDB(t)
	user, plan := seedSubscriptionEntitlementUserAndPlan(t)
	tradeNo := "SUBMAN-CONTROLLER"
	require.NoError(t, (&model.SubscriptionOrder{
		UserId:          user.Id,
		PlanId:          plan.Id,
		Money:           plan.PriceAmount,
		TradeNo:         tradeNo,
		PaymentMethod:   model.PaymentMethodManualWechat,
		PaymentProvider: model.PaymentProviderManualSubscription,
		Status:          common.TopUpStatusPending,
		CreateTime:      time.Now().Unix(),
	}).Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/subscription/admin/manual/complete",
		bytes.NewBufferString(`{"trade_no":"`+tradeNo+`"}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	AdminCompleteManualSubscription(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)

	has, err := model.HasActiveUserSubscriptionFeature(user.Id, model.SubscriptionFeatureWechatBridge)
	require.NoError(t, err)
	require.True(t, has)
}
