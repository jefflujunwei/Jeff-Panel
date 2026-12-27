package panel

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/api/api_v1/common/base"
	"sun-panel/global"
	"sun-panel/lib/chromeclient"
	"sun-panel/lib/secretseal"
	"sun-panel/models"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
)

type ChromeApi struct{}

type chromeRuntimeInstanceView struct {
	ID            uint   `json:"id"`
	Name          string `json:"name"`
	RegionTag     string `json:"regionTag"`
	PublicURL     string `json:"publicUrl"`
	IsDefault     bool   `json:"isDefault"`
	SingleTabMode bool   `json:"singleTabMode"`
	LastDriver    string `json:"lastDriver"`
	LastVersion   string `json:"lastVersion"`
}

type chromeLaunchReq struct {
	TargetURL    string `json:"targetUrl"`
	Mode         string `json:"mode"` // "ticket" (default) | "open" (single-tab in-place attempt with ticket fallback)
	KeepAliveMin int    `json:"keepAliveMin"`
}

type chromeLaunchResp struct {
	Reused        bool   `json:"reused"`
	LaunchURL     string `json:"launchUrl,omitempty"`
	State         string `json:"state"`
	ExpiresIn     int    `json:"expiresIn,omitempty"`
	SingleTabMode bool   `json:"singleTabMode"`
	UIMode        string `json:"uiMode,omitempty"`
}

type chromeKeepAliveReq struct {
	Minutes int `json:"minutes"`
}

func operatorIDForUser(user models.User) string {
	return fmt.Sprintf("u_%d", user.ID)
}

func loadAccessibleChromeInstance(c *gin.Context) (*models.CloudBrowserInstance, *chromeclient.Client, models.User, bool) {
	userInfo, ok := base.GetCurrentUserInfo(c)
	if !ok || userInfo.ID == 0 {
		apiReturn.ErrorByCode(c, 1000)
		return nil, nil, userInfo, false
	}

	rawID := strings.TrimSpace(c.Param("id"))
	id64, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil || id64 == 0 {
		apiReturn.ErrorParamFomat(c, "无效的云浏览器实例 ID")
		return nil, nil, userInfo, false
	}

	var inst models.CloudBrowserInstance
	if err := global.Db.First(&inst, uint(id64)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			apiReturn.Error(c, "云浏览器实例不存在")
			return nil, nil, userInfo, false
		}
		apiReturn.ErrorDatabase(c, err.Error())
		return nil, nil, userInfo, false
	}

	if !inst.Enabled {
		apiReturn.Error(c, "该云浏览器实例已停用")
		return nil, nil, userInfo, false
	}
	if userInfo.Role != 1 && !inst.AllowUserUse {
		apiReturn.ErrorNoAccess(c)
		return nil, nil, userInfo, false
	}

	secret, err := secretseal.UnsealWithAAD(models.CloudBrowserSealPurpose, inst.SealAAD(), inst.ApiSecretSealed)
	if err != nil {
		apiReturn.Error(c, "云浏览器密钥解封失败，请联系管理员重新保存配置")
		return nil, nil, userInfo, false
	}

	cli, err := chromeclient.New(inst.ControlURL(), secret, chromeclient.Options{
		AllowLoopback:      inst.AllowLoopback,
		InsecureSkipVerify: inst.InsecureSkipVerify,
		Timeout:            20 * time.Second,
	})
	if err != nil {
		apiReturn.Error(c, "云浏览器地址校验失败: "+err.Error())
		return nil, nil, userInfo, false
	}

	return &inst, cli, userInfo, true
}

func formatRuntimeChromeErr(err error) string {
	var apiErr *chromeclient.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return "云浏览器 API 密钥认证失败（401），请管理员检查配置"
		case http.StatusTooManyRequests:
			return "云浏览器并发实例已满（429），请稍后再试或休眠闲置工作区"
		case http.StatusBadGateway:
			return "云浏览器唤醒或内部通信失败（502），请稍后重试"
		default:
			if apiErr.Message != "" {
				return apiErr.Message
			}
			return apiErr.Error()
		}
	}
	return err.Error()
}

// Instances returns the enabled cloud browser instances accessible to the logged-in user.
// Never exposes internalUrl or secret masks.
func (a *ChromeApi) Instances(c *gin.Context) {
	userInfo, ok := base.GetCurrentUserInfo(c)
	if !ok || userInfo.ID == 0 {
		apiReturn.ErrorByCode(c, 1000)
		return
	}

	query := global.Db.Where("enabled = ?", true)
	if userInfo.Role != 1 {
		query = query.Where("allow_user_use = ?", true)
	}

	var list []models.CloudBrowserInstance
	if err := query.Order("is_default DESC, sort_order ASC, id ASC").Find(&list).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	views := make([]chromeRuntimeInstanceView, 0, len(list))
	for _, item := range list {
		views = append(views, chromeRuntimeInstanceView{
			ID:            item.ID,
			Name:          item.Name,
			RegionTag:     item.RegionTag,
			PublicURL:     item.PublicURL,
			IsDefault:     item.IsDefault,
			SingleTabMode: item.SingleTabMode,
			LastDriver:    item.LastDriver,
			LastVersion:   item.LastVersion,
		})
	}
	apiReturn.SuccessListData(c, views, int64(len(views)))
}

// Status returns live lifecycle status (SLEEPING/WAKING/READY, activeWs, sleepInSec, keepAliveUntil)
// for the current user's isolated workspace on the selected instance.
func (a *ChromeApi) Status(c *gin.Context) {
	inst, cli, userInfo, ok := loadAccessibleChromeInstance(c)
	if !ok {
		return
	}

	st, err := cli.Status(c.Request.Context(), operatorIDForUser(userInfo))
	if err != nil {
		apiReturn.Error(c, "获取云浏览器状态失败: "+formatRuntimeChromeErr(err))
		return
	}

	singleTabMode := inst.SingleTabMode
	if st.SingleTabMode != nil {
		singleTabMode = *st.SingleTabMode
	} else if who, wErr := cli.WhoAmI(c.Request.Context()); wErr == nil && who != nil {
		singleTabMode = who.SingleTabMode
	}
	if singleTabMode != inst.SingleTabMode {
		_ = global.Db.Model(&models.CloudBrowserInstance{}).Where("id = ?", inst.ID).Update("single_tab_mode", singleTabMode).Error
	}

	apiReturn.SuccessData(c, gin.H{
		"instanceId":         inst.ID,
		"state":              st.State,
		"activeWs":           st.ActiveWS,
		"lastActiveAt":       st.LastActiveAt,
		"idleTimeoutSec":     st.IdleTimeoutSec,
		"disconnectGraceSec": st.DisconnectGraceSec,
		"sleepInSec":         st.SleepInSec,
		"keepAliveUntil":     st.KeepAliveUntil,
		"lastError":          st.LastError,
		"singleTabMode":      singleTabMode,
	})
}

// Launch issues a 30-second one-time launchUrl (or performs in-place single-tab navigation when requested).
func (a *ChromeApi) Launch(c *gin.Context) {
	inst, cli, userInfo, ok := loadAccessibleChromeInstance(c)
	if !ok {
		return
	}

	var req chromeLaunchReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
			apiReturn.ErrorParamFomat(c, err.Error())
			return
		}
	}

	targetURL, err := chromeclient.ValidateTargetURL(req.TargetURL)
	if err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	keepAliveMin := req.KeepAliveMin
	if keepAliveMin < 0 {
		keepAliveMin = 0
	}
	if keepAliveMin > 360 {
		keepAliveMin = 360
	}

	opID := operatorIDForUser(userInfo)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))

	// In-place single-tab reuse path: if frontend already has an open cloud browser window and requests mode="open",
	// try POST /api/v1/open with wakeNow=false first; if container is sleeping (409), transparently fall back to ticket launch.
	if mode == "open" && targetURL != "" {
		openResp, openErr := cli.OpenURL(c.Request.Context(), chromeclient.OpenRequest{
			URL:     targetURL,
			UserID:  opID,
			WakeNow: false,
		})
		if openErr == nil && openResp != nil && openResp.OK {
			if openResp.SingleTabMode != inst.SingleTabMode {
				_ = global.Db.Model(&models.CloudBrowserInstance{}).Where("id = ?", inst.ID).Update("single_tab_mode", openResp.SingleTabMode).Error
			}
			apiReturn.SuccessData(c, chromeLaunchResp{
				Reused:        true,
				State:         openResp.State,
				SingleTabMode: openResp.SingleTabMode,
			})
			return
		}
		var apiErr *chromeclient.APIError
		if openErr != nil && (!errors.As(openErr, &apiErr) || apiErr.StatusCode != http.StatusConflict) {
			// Fall back to ticket launch only for 409 browser_not_ready; still allow ticket fallback on 404/405 for older gateways.
			if !errors.As(openErr, &apiErr) || (apiErr.StatusCode != http.StatusNotFound && apiErr.StatusCode != http.StatusMethodNotAllowed) {
				apiReturn.Error(c, "原位切换网址失败: "+formatRuntimeChromeErr(openErr))
				return
			}
		}
	}

	tkResp, err := cli.CreateTicket(c.Request.Context(), chromeclient.TicketRequest{
		TargetURL:    targetURL,
		OperatorID:   opID,
		UserID:       opID,
		Caller:       "jeff-panel",
		WakeNow:      true,
		KeepAliveMin: keepAliveMin,
	})
	if err != nil {
		apiReturn.Error(c, "启动云浏览器失败: "+formatRuntimeChromeErr(err))
		return
	}

	launchURL, err := chromeclient.BuildLaunchURL(inst.PublicURL, tkResp.LaunchPath)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	if tkResp.SingleTabMode != inst.SingleTabMode {
		_ = global.Db.Model(&models.CloudBrowserInstance{}).Where("id = ?", inst.ID).Update("single_tab_mode", tkResp.SingleTabMode).Error
	}

	apiReturn.SuccessData(c, chromeLaunchResp{
		Reused:        false,
		LaunchURL:     launchURL,
		State:         tkResp.State,
		ExpiresIn:     tkResp.ExpiresIn,
		SingleTabMode: tkResp.SingleTabMode,
		UIMode:        tkResp.UIMode,
	})
}

// Sleep gracefully stops the user's cloud browser workspace to reclaim RAM back to 0 MB.
func (a *ChromeApi) Sleep(c *gin.Context) {
	_, cli, userInfo, ok := loadAccessibleChromeInstance(c)
	if !ok {
		return
	}

	res, err := cli.Sleep(c.Request.Context(), operatorIDForUser(userInfo))
	if err != nil {
		apiReturn.Error(c, "休眠云浏览器失败: "+formatRuntimeChromeErr(err))
		return
	}
	apiReturn.SuccessData(c, res)
}

// KeepAlive sets or clears (minutes=0) a temporary anti-sleep lock (up to 360 minutes).
func (a *ChromeApi) KeepAlive(c *gin.Context) {
	_, cli, userInfo, ok := loadAccessibleChromeInstance(c)
	if !ok {
		return
	}

	var req chromeKeepAliveReq
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Minutes < 0 || req.Minutes > 360 {
		apiReturn.ErrorParamFomat(c, "保活时长需在 0–360 分钟之间")
		return
	}

	res, err := cli.KeepAlive(c.Request.Context(), operatorIDForUser(userInfo), req.Minutes)
	if err != nil {
		apiReturn.Error(c, "设置保活失败: "+formatRuntimeChromeErr(err))
		return
	}
	apiReturn.SuccessData(c, res)
}
