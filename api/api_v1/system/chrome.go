package system

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/api/api_v1/common/base"
	"sun-panel/global"
	"sun-panel/lib/chromeclient"
	"sun-panel/lib/secretseal"
	"sun-panel/models"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
)

type ChromeApi struct{}

var chromeConfigMu sync.Mutex

type chromeInstanceAdminView struct {
	ID                 uint   `json:"id"`
	Name               string `json:"name"`
	RegionTag          string `json:"regionTag"`
	PublicURL          string `json:"publicUrl"`
	InternalURL        string `json:"internalUrl"`
	SecretPrefix       string `json:"secretPrefix"`
	SecretSuffix       string `json:"secretSuffix"`
	SecretMasked       string `json:"secretMasked"`
	HasSecret          bool   `json:"hasSecret"`
	Enabled            bool   `json:"enabled"`
	IsDefault          bool   `json:"isDefault"`
	AllowUserUse       bool   `json:"allowUserUse"`
	SortOrder          int    `json:"sortOrder"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	AllowLoopback      bool   `json:"allowLoopback"`
	LastDriver         string `json:"lastDriver"`
	LastVersion        string `json:"lastVersion"`
	SingleTabMode      bool   `json:"singleTabMode"`
}

type chromeInstanceSaveReq struct {
	Name               string `json:"name"`
	RegionTag          string `json:"regionTag"`
	PublicURL          string `json:"publicUrl"`
	InternalURL        string `json:"internalUrl"`
	ApiSecret          string `json:"apiSecret"`
	Enabled            *bool  `json:"enabled"`
	IsDefault          *bool  `json:"isDefault"`
	AllowUserUse       *bool  `json:"allowUserUse"`
	SortOrder          *int   `json:"sortOrder"`
	InsecureSkipVerify *bool  `json:"insecureSkipVerify"`
	AllowLoopback      *bool  `json:"allowLoopback"`
}

type chromeSortItem struct {
	ID        uint `json:"id"`
	SortOrder int  `json:"sortOrder"`
}

type chromeSortReq struct {
	Items []chromeSortItem `json:"items"`
}

type chromeTestDraftReq struct {
	PublicURL          string `json:"publicUrl"`
	InternalURL        string `json:"internalUrl"`
	ApiSecret          string `json:"apiSecret"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	AllowLoopback      bool   `json:"allowLoopback"`
}

type chromeTestResult struct {
	OK            bool     `json:"ok"`
	Version       string   `json:"version"`
	BrandName     string   `json:"brandName,omitempty"`
	Driver        string   `json:"driver"`
	PoolEnabled   bool     `json:"poolEnabled"`
	State         string   `json:"state"`
	SingleTabMode bool     `json:"singleTabMode"`
	DefaultUIMode string   `json:"defaultUiMode,omitempty"`
	LatencyMs     int64    `json:"latencyMs"`
	Capabilities  []string `json:"capabilities,omitempty"`
}

func toAdminView(m models.CloudBrowserInstance) chromeInstanceAdminView {
	return chromeInstanceAdminView{
		ID:                 m.ID,
		Name:               m.Name,
		RegionTag:          m.RegionTag,
		PublicURL:          m.PublicURL,
		InternalURL:        m.InternalURL,
		SecretPrefix:       m.SecretPrefix,
		SecretSuffix:       m.SecretSuffix,
		SecretMasked:       m.SecretMasked(),
		HasSecret:          strings.TrimSpace(m.ApiSecretSealed) != "",
		Enabled:            m.Enabled,
		IsDefault:          m.IsDefault,
		AllowUserUse:       m.AllowUserUse,
		SortOrder:          m.SortOrder,
		InsecureSkipVerify: m.InsecureSkipVerify,
		AllowLoopback:      m.AllowLoopback,
		LastDriver:         m.LastDriver,
		LastVersion:        m.LastVersion,
		SingleTabMode:      m.SingleTabMode,
	}
}

func parseInstanceIDParam(c *gin.Context) (uint, bool) {
	raw := strings.TrimSpace(c.Param("id"))
	id64, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id64 == 0 {
		apiReturn.ErrorParamFomat(c, "无效的云浏览器实例 ID")
		return 0, false
	}
	return uint(id64), true
}

func truncateChromeRunes(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}

func validateInstanceURLs(publicRaw, internalRaw string, allowLoopback bool) (string, string, error) {
	// PublicURL is opened by user's browser; still validate protocol/SSRF (allowing LAN IP when allowLoopback=true).
	pubURL, err := chromeclient.ValidateEndpointURL(publicRaw, allowLoopback)
	if err != nil {
		return "", "", errors.New("公网访问地址无效: " + err.Error())
	}
	intRaw := strings.TrimSpace(internalRaw)
	if intRaw == "" {
		return pubURL, "", nil
	}
	intURL, err := chromeclient.ValidateEndpointURL(intRaw, allowLoopback)
	if err != nil {
		return "", "", errors.New("内网控制地址无效: " + err.Error())
	}
	return pubURL, intURL, nil
}

func probeChromeGateway(ctx context.Context, controlURL, apiSecret string, allowLoopback, insecureSkipVerify bool) (*chromeTestResult, error) {
	cli, err := chromeclient.New(controlURL, apiSecret, chromeclient.Options{
		AllowLoopback:      allowLoopback,
		InsecureSkipVerify: insecureSkipVerify,
		Timeout:            10 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	start := time.Now()
	health, err := cli.Health(ctx)
	if err != nil {
		return nil, err
	}
	latency := time.Since(start).Milliseconds()

	res := &chromeTestResult{
		OK:           health.OK,
		Version:      health.Version,
		BrandName:    health.BrandName,
		Driver:       health.Driver,
		PoolEnabled:  health.PoolEnabled,
		State:        health.State,
		LatencyMs:    latency,
		Capabilities: health.Capabilities,
	}

	// Best-effort /api/v1/whoami to synchronize singleTabMode and defaultUiMode.
	if who, wErr := cli.WhoAmI(ctx); wErr == nil && who != nil {
		res.SingleTabMode = who.SingleTabMode
		res.DefaultUIMode = who.DefaultUIMode
		if res.BrandName == "" {
			res.BrandName = who.BrandName
		}
		if res.Version == "" {
			res.Version = who.Version
		}
		if res.Driver == "" {
			res.Driver = who.Driver
		}
	}

	return res, nil
}

func formatChromeClientErr(err error) string {
	var apiErr *chromeclient.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return "云浏览器 API 密钥无效或已停用（HTTP 401）"
		case http.StatusTooManyRequests:
			return "云浏览器并发实例已达上限，请稍后重试（HTTP 429）"
		default:
			if apiErr.Message != "" {
				return apiErr.Message
			}
			return apiErr.Error()
		}
	}
	return err.Error()
}

func (a *ChromeApi) List(c *gin.Context) {
	var list []models.CloudBrowserInstance
	if err := global.Db.Order("sort_order ASC, id ASC").Find(&list).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	views := make([]chromeInstanceAdminView, 0, len(list))
	for _, item := range list {
		views = append(views, toAdminView(item))
	}
	apiReturn.SuccessListData(c, views, int64(len(views)))
}

func (a *ChromeApi) Create(c *gin.Context) {
	var req chromeInstanceSaveReq
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	name := truncateChromeRunes(req.Name, 64)
	if name == "" {
		apiReturn.ErrorParamFomat(c, "请填写实例名称")
		return
	}
	regionTag := truncateChromeRunes(req.RegionTag, 32)
	apiSecret := strings.TrimSpace(req.ApiSecret)
	if len(apiSecret) < 16 {
		apiReturn.ErrorParamFomat(c, "请填写有效的 API 密钥（至少 16 位）")
		return
	}

	allowLoopback := req.AllowLoopback != nil && *req.AllowLoopback
	insecureSkip := req.InsecureSkipVerify != nil && *req.InsecureSkipVerify
	pubURL, intURL, err := validateInstanceURLs(req.PublicURL, req.InternalURL, allowLoopback)
	if err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	isDefault := req.IsDefault != nil && *req.IsDefault
	allowUser := req.AllowUserUse != nil && *req.AllowUserUse

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	var created models.CloudBrowserInstance
	err = global.Db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.CloudBrowserInstance{}).Count(&count).Error; err != nil {
			return err
		}
		if count >= models.MaxCloudBrowserInstances {
			return errors.New("云浏览器实例数量已达上限（最多 8 个）")
		}

		// Automatically mark the first enabled instance as default if no default exists yet.
		if enabled && !isDefault {
			var defCount int64
			if err := tx.Model(&models.CloudBrowserInstance{}).Where("is_default = ?", true).Count(&defCount).Error; err == nil && defCount == 0 {
				isDefault = true
			}
		}

		sortOrder := int(count) + 1
		if req.SortOrder != nil {
			sortOrder = *req.SortOrder
		}

		if isDefault {
			if err := tx.Model(&models.CloudBrowserInstance{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}

		pref, suf := secretseal.MaskSecret(apiSecret)
		inst := models.CloudBrowserInstance{
			Name:               name,
			RegionTag:          regionTag,
			PublicURL:          pubURL,
			InternalURL:        intURL,
			ApiSecretSealed:    "pending",
			SecretPrefix:       pref,
			SecretSuffix:       suf,
			Enabled:            enabled,
			IsDefault:          isDefault,
			AllowUserUse:       allowUser,
			SortOrder:          sortOrder,
			InsecureSkipVerify: insecureSkip,
			AllowLoopback:      allowLoopback,
		}
		if err := tx.Create(&inst).Error; err != nil {
			return err
		}
		sealed, sealErr := secretseal.SealWithAAD(models.CloudBrowserSealPurpose, inst.SealAAD(), apiSecret)
		if sealErr != nil {
			return sealErr
		}
		if err := tx.Model(&inst).Update("api_secret_sealed", sealed).Error; err != nil {
			return err
		}
		inst.ApiSecretSealed = sealed
		created = inst
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "上限") {
			apiReturn.ErrorParamFomat(c, err.Error())
			return
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	apiReturn.SuccessData(c, toAdminView(created))
}

func (a *ChromeApi) Update(c *gin.Context) {
	id, ok := parseInstanceIDParam(c)
	if !ok {
		return
	}
	var req chromeInstanceSaveReq
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	var existing models.CloudBrowserInstance
	if err := global.Db.First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			apiReturn.Error(c, "云浏览器实例不存在")
			return
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	name := existing.Name
	if strings.TrimSpace(req.Name) != "" {
		name = truncateChromeRunes(req.Name, 64)
	}
	regionTag := truncateChromeRunes(req.RegionTag, 32)

	allowLoopback := existing.AllowLoopback
	if req.AllowLoopback != nil {
		allowLoopback = *req.AllowLoopback
	}
	insecureSkip := existing.InsecureSkipVerify
	if req.InsecureSkipVerify != nil {
		insecureSkip = *req.InsecureSkipVerify
	}

	pubURL, intURL, err := validateInstanceURLs(req.PublicURL, req.InternalURL, allowLoopback)
	if err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	nextControlURL := pubURL
	if intURL != "" {
		nextControlURL = intURL
	}
	apiSecret := strings.TrimSpace(req.ApiSecret)

	// Security hardening: if control endpoint changed or TLS/loopback policy relaxed, require re-entering API key
	// so a saved sealed secret can never be redirected to an untrusted host or downgraded connection.
	endpointChanged := nextControlURL != existing.ControlURL()
	relaxedLoopback := !existing.AllowLoopback && allowLoopback
	relaxedTLS := !existing.InsecureSkipVerify && insecureSkip
	if apiSecret == "" && (endpointChanged || relaxedLoopback || relaxedTLS) {
		apiReturn.ErrorParamFomat(c, "修改控制地址或放宽内网/TLS 校验策略时，为确保安全请重新填写 API 密钥")
		return
	}
	if apiSecret != "" && len(apiSecret) < 16 {
		apiReturn.ErrorParamFomat(c, "请填写有效的 API 密钥（至少 16 位）")
		return
	}

	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	isDefault := existing.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	allowUser := existing.AllowUserUse
	if req.AllowUserUse != nil {
		allowUser = *req.AllowUserUse
	}
	sortOrder := existing.SortOrder
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}

	var updated models.CloudBrowserInstance
	err = global.Db.Transaction(func(tx *gorm.DB) error {
		if isDefault {
			if err := tx.Model(&models.CloudBrowserInstance{}).Where("id <> ? AND is_default = ?", existing.ID, true).Update("is_default", false).Error; err != nil {
				return err
			}
		}

		updates := map[string]any{
			"name":                 name,
			"region_tag":           regionTag,
			"public_url":           pubURL,
			"internal_url":         intURL,
			"enabled":              enabled,
			"is_default":           isDefault,
			"allow_user_use":       allowUser,
			"sort_order":           sortOrder,
			"insecure_skip_verify": insecureSkip,
			"allow_loopback":       allowLoopback,
		}
		if apiSecret != "" {
			sealed, sealErr := secretseal.SealWithAAD(models.CloudBrowserSealPurpose, existing.SealAAD(), apiSecret)
			if sealErr != nil {
				return sealErr
			}
			pref, suf := secretseal.MaskSecret(apiSecret)
			updates["api_secret_sealed"] = sealed
			updates["secret_prefix"] = pref
			updates["secret_suffix"] = suf
		}

		if err := tx.Model(&models.CloudBrowserInstance{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&updated, existing.ID).Error
	})
	if err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	apiReturn.SuccessData(c, toAdminView(updated))
}

func (a *ChromeApi) Delete(c *gin.Context) {
	id, ok := parseInstanceIDParam(c)
	if !ok {
		return
	}

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	err := global.Db.Transaction(func(tx *gorm.DB) error {
		var existing models.CloudBrowserInstance
		if err := tx.First(&existing, id).Error; err != nil {
			return err
		}
		// Hard delete to physically erase sealed API secret ciphertext.
		if err := tx.Unscoped().Delete(&models.CloudBrowserInstance{}, id).Error; err != nil {
			return err
		}
		if existing.IsDefault {
			var fallback models.CloudBrowserInstance
			if err := tx.Where("enabled = ?", true).Order("sort_order ASC, id ASC").First(&fallback).Error; err == nil {
				_ = tx.Model(&fallback).Update("is_default", true).Error
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			apiReturn.Error(c, "云浏览器实例不存在")
			return
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	apiReturn.Success(c)
}

func (a *ChromeApi) Sort(c *gin.Context) {
	var req chromeSortReq
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if len(req.Items) == 0 || len(req.Items) > models.MaxCloudBrowserInstances {
		apiReturn.ErrorParamFomat(c, "排序参数无效")
		return
	}

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	err := global.Db.Transaction(func(tx *gorm.DB) error {
		for _, item := range req.Items {
			if item.ID == 0 {
				continue
			}
			if err := tx.Model(&models.CloudBrowserInstance{}).Where("id = ?", item.ID).Update("sort_order", item.SortOrder).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	apiReturn.Success(c)
}

func (a *ChromeApi) TestDraft(c *gin.Context) {
	var req chromeTestDraftReq
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	apiSecret := strings.TrimSpace(req.ApiSecret)
	if len(apiSecret) < 16 {
		apiReturn.ErrorParamFomat(c, "请填写 API 密钥后再测试连接")
		return
	}
	pubURL, intURL, err := validateInstanceURLs(req.PublicURL, req.InternalURL, req.AllowLoopback)
	if err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	controlURL := pubURL
	if intURL != "" {
		controlURL = intURL
	}

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	res, err := probeChromeGateway(c.Request.Context(), controlURL, apiSecret, req.AllowLoopback, req.InsecureSkipVerify)
	if err != nil {
		apiReturn.Error(c, "连接失败: "+formatChromeClientErr(err))
		return
	}
	apiReturn.SuccessData(c, res)
}

func (a *ChromeApi) Test(c *gin.Context) {
	id, ok := parseInstanceIDParam(c)
	if !ok {
		return
	}

	chromeConfigMu.Lock()
	defer chromeConfigMu.Unlock()

	var inst models.CloudBrowserInstance
	if err := global.Db.First(&inst, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			apiReturn.Error(c, "云浏览器实例不存在")
			return
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	secret, err := secretseal.UnsealWithAAD(models.CloudBrowserSealPurpose, inst.SealAAD(), inst.ApiSecretSealed)
	if err != nil {
		apiReturn.Error(c, "本地密钥解封失败，请重新保存实例 API 密钥")
		return
	}

	res, err := probeChromeGateway(c.Request.Context(), inst.ControlURL(), secret, inst.AllowLoopback, inst.InsecureSkipVerify)
	if err != nil {
		apiReturn.Error(c, "连接失败: "+formatChromeClientErr(err))
		return
	}

	_ = global.Db.Model(&models.CloudBrowserInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
		"last_driver":     truncateChromeRunes(res.Driver, 32),
		"last_version":    truncateChromeRunes(res.Version, 32),
		"single_tab_mode": res.SingleTabMode,
	}).Error

	apiReturn.SuccessData(c, res)
}

func (a *ChromeApi) Reveal(c *gin.Context) {
	id, ok := parseInstanceIDParam(c)
	if !ok {
		return
	}

	var inst models.CloudBrowserInstance
	if err := global.Db.First(&inst, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			apiReturn.Error(c, "云浏览器实例不存在")
			return
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	secret, err := secretseal.UnsealWithAAD(models.CloudBrowserSealPurpose, inst.SealAAD(), inst.ApiSecretSealed)
	if err != nil {
		apiReturn.Error(c, "本地密钥解封失败，请重新保存 API 密钥")
		return
	}

	userInfo, _ := base.GetCurrentUserInfo(c)
	if global.Logger != nil {
		global.Logger.Infof("[audit] cloud_browser_secret_reveal adminId=%d username=%s instanceId=%d instanceName=%q ip=%s",
			userInfo.ID, userInfo.Username, inst.ID, inst.Name, c.ClientIP())
	}

	apiReturn.SuccessData(c, gin.H{
		"apiSecret": secret,
	})
}
