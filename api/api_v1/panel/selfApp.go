package panel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sun-panel/api/api_v1/common/apiData/commonApiStructs"
	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/api/api_v1/common/base"
	"sun-panel/global"
	"sun-panel/lib/siteFavicon"
	"sun-panel/models"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
)

type SelfApp struct {
}

const (
	maxSelfAppProbeCount = 24
	selfAppProbeTimeout  = 4 * time.Second
)

var (
	selfAppInitLockPool keyedLockPool[uint]
	reSelfAppHexColor   = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)
)

type selfAppEditRequest struct {
	ID          uint   `json:"id"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	Category    string `json:"category"`
	Stack       string `json:"stack"`
	Icon        string `json:"icon"`
	AccentColor string `json:"accentColor"`
	DomainUrl   string `json:"domainUrl"`
	HealthUrl   string `json:"healthUrl"`
	VpsEndpoint string `json:"vpsEndpoint"`
	LocalPort   string `json:"localPort"`
	LocalUrl    string `json:"localUrl"`
	RepoUrl     string `json:"repoUrl"`
	RepoPrivate *bool  `json:"repoPrivate"`
	DeployStage string `json:"deployStage"`
	Note        string `json:"note"`
	Sort        int    `json:"sort"`
	IsPrivate   *bool  `json:"isPrivate"`
}

type selfAppProbeRequest struct {
	Ids []uint `json:"ids"`
}

type selfAppProbeResult struct {
	ID         uint   `json:"id"`
	Online     bool   `json:"online"`
	StatusCode int    `json:"statusCode"`
	LatencyMs  int64  `json:"latencyMs"`
	CheckedAt  string `json:"checkedAt"`
	Error      string `json:"error,omitempty"`
}

func normalizeSelfAppStage(raw, domainUrl, vpsEndpoint string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	switch s {
	case "online", "vps", "local", "mobile":
		return s
	}
	if strings.TrimSpace(domainUrl) != "" {
		return "online"
	}
	if strings.TrimSpace(vpsEndpoint) != "" {
		return "vps"
	}
	return "local"
}

func normalizeSelfAppColor(raw string) string {
	s := strings.TrimSpace(raw)
	if reSelfAppHexColor.MatchString(s) {
		return s
	}
	return "#0E8B67"
}

func normalizeSelfAppIcon(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "lucide:box"
	}
	return truncateRunes(s, 120)
}

func ensureDefaultSelfApps(db *gorm.DB, userID uint) error {
	if db == nil || userID == 0 {
		return nil
	}
	var totalAny int64
	if err := db.Unscoped().Model(&models.SelfApp{}).Where("user_id=?", userID).Count(&totalAny).Error; err != nil {
		return err
	}
	if totalAny > 0 {
		return nil
	}

	unlock := selfAppInitLockPool.Lock(userID)
	defer unlock()

	return db.Transaction(func(tx *gorm.DB) error {
		var recheck int64
		if err := tx.Unscoped().Model(&models.SelfApp{}).Where("user_id=?", userID).Count(&recheck).Error; err != nil {
			return err
		}
		if recheck > 0 {
			return nil
		}
		defaults := models.DefaultSelfApps(userID)
		if len(defaults) == 0 {
			return nil
		}
		return tx.Create(&defaults).Error
	})
}

func (a *SelfApp) GetList(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	readOnly := base.GetCurrentVisitMode(c) == base.VISIT_MODE_PUBLIC

	if !readOnly {
		if err := ensureDefaultSelfApps(global.Db, userInfo.ID); err != nil {
			apiReturn.ErrorDatabase(c, err.Error())
			return
		}
	}

	list := []models.SelfApp{}
	query := global.Db.Order("sort ASC, id ASC").Where("user_id=?", userInfo.ID)
	if readOnly {
		query = query.Where("(is_private = ? OR is_private IS NULL)", false)
	}
	if err := query.Find(&list).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	apiReturn.SuccessListData(c, list, int64(len(list)))
}

func (a *SelfApp) Edit(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	req := selfAppEditRequest{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	title := truncateRunes(strings.TrimSpace(req.Title), 120)
	if title == "" {
		apiReturn.ErrorParamFomat(c, "Title is mandatory")
		return
	}

	domainUrl, okDomain := sanitizeNavigationURL(req.DomainUrl)
	if !okDomain {
		apiReturn.ErrorParamFomat(c, "Invalid domainUrl")
		return
	}
	healthUrl, okHealth := sanitizeNavigationURL(req.HealthUrl)
	if !okHealth {
		apiReturn.ErrorParamFomat(c, "Invalid healthUrl")
		return
	}
	localUrl, okLocal := sanitizeNavigationURL(req.LocalUrl)
	if !okLocal {
		apiReturn.ErrorParamFomat(c, "Invalid localUrl")
		return
	}
	repoUrl, okRepo := sanitizeNavigationURL(req.RepoUrl)
	if !okRepo {
		apiReturn.ErrorParamFomat(c, "Invalid repoUrl")
		return
	}

	subtitle := truncateRunes(strings.TrimSpace(req.Subtitle), 240)
	category := truncateRunes(strings.TrimSpace(req.Category), 40)
	if category == "" {
		category = "自研应用"
	}
	stack := truncateRunes(strings.TrimSpace(req.Stack), 120)
	icon := normalizeSelfAppIcon(req.Icon)
	accentColor := normalizeSelfAppColor(req.AccentColor)
	vpsEndpoint := truncateRunes(strings.TrimSpace(req.VpsEndpoint), 120)
	localPort := truncateRunes(strings.TrimSpace(req.LocalPort), 64)
	deployStage := normalizeSelfAppStage(req.DeployStage, domainUrl, vpsEndpoint)
	note := truncateRunes(strings.TrimSpace(req.Note), maxItemNoteRunes)

	if req.ID != 0 {
		var existing models.SelfApp
		if err := global.Db.Where("id=? AND user_id=?", req.ID, userInfo.ID).First(&existing).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				apiReturn.ErrorDataNotFound(c)
				return
			}
			apiReturn.ErrorDatabase(c, err.Error())
			return
		}

		repoPrivate := existing.RepoPrivate
		if req.RepoPrivate != nil {
			repoPrivate = *req.RepoPrivate
		}
		isPrivate := existing.IsPrivate
		if req.IsPrivate != nil {
			isPrivate = *req.IsPrivate
		}
		sortVal := existing.Sort
		if req.Sort != 0 {
			sortVal = req.Sort
		}

		updateMap := map[string]any{
			"title":        title,
			"subtitle":     subtitle,
			"category":     category,
			"stack":        stack,
			"icon":         icon,
			"accent_color": accentColor,
			"domain_url":   domainUrl,
			"health_url":   healthUrl,
			"vps_endpoint": vpsEndpoint,
			"local_port":   localPort,
			"local_url":    localUrl,
			"repo_url":     repoUrl,
			"repo_private": repoPrivate,
			"deploy_stage": deployStage,
			"note":         note,
			"sort":         sortVal,
			"is_private":   isPrivate,
		}
		if err := global.Db.Model(&models.SelfApp{}).
			Where("id=? AND user_id=?", req.ID, userInfo.ID).
			Updates(updateMap).Error; err != nil {
			apiReturn.ErrorDatabase(c, err.Error())
			return
		}

		var refreshed models.SelfApp
		if err := global.Db.Where("id=? AND user_id=?", req.ID, userInfo.ID).First(&refreshed).Error; err != nil {
			apiReturn.ErrorDatabase(c, err.Error())
			return
		}
		apiReturn.SuccessData(c, refreshed)
		return
	}

	sortVal := req.Sort
	if sortVal == 0 {
		var maxSort int
		_ = global.Db.Model(&models.SelfApp{}).
			Where("user_id=?", userInfo.ID).
			Select("COALESCE(MAX(sort), 0)").
			Scan(&maxSort).Error
		sortVal = maxSort + 1
	}

	repoPrivate := true
	if req.RepoPrivate != nil {
		repoPrivate = *req.RepoPrivate
	}
	isPrivate := false
	if req.IsPrivate != nil {
		isPrivate = *req.IsPrivate
	}

	created := models.SelfApp{
		Title:       title,
		Subtitle:    subtitle,
		Category:    category,
		Stack:       stack,
		Icon:        icon,
		AccentColor: accentColor,
		DomainUrl:   domainUrl,
		HealthUrl:   healthUrl,
		VpsEndpoint: vpsEndpoint,
		LocalPort:   localPort,
		LocalUrl:    localUrl,
		RepoUrl:     repoUrl,
		RepoPrivate: repoPrivate,
		DeployStage: deployStage,
		Note:        note,
		Sort:        sortVal,
		IsPrivate:   isPrivate,
		UserId:      userInfo.ID,
	}
	if err := global.Db.Create(&created).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, created)
}

func (a *SelfApp) Deletes(c *gin.Context) {
	req := commonApiStructs.RequestDeleteIds[uint]{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if len(req.Ids) == 0 {
		apiReturn.Success(c)
		return
	}
	userInfo, _ := base.GetCurrentUserInfo(c)
	if err := global.Db.Delete(&models.SelfApp{}, "id in ? AND user_id=?", req.Ids, userInfo.ID).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	apiReturn.Success(c)
}

func (a *SelfApp) SaveSort(c *gin.Context) {
	req := commonApiStructs.SortRequest{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if len(req.SortItems) > maxSortItemsPerRequest {
		apiReturn.ErrorParamFomat(c, "Too many sort items")
		return
	}
	userInfo, _ := base.GetCurrentUserInfo(c)
	if err := global.Db.Transaction(func(tx *gorm.DB) error {
		for _, v := range req.SortItems {
			if err := tx.Model(&models.SelfApp{}).
				Where("user_id=? AND id=?", userInfo.ID, v.Id).
				Update("sort", v.Sort).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}
	apiReturn.Success(c)
}

var selfAppProbeHTTPClientFactory = func() *http.Client {
	return siteFavicon.SafeHTTPClient()
}

func probeSingleSelfApp(ctx context.Context, client *http.Client, app models.SelfApp) selfAppProbeResult {
	target := strings.TrimSpace(app.HealthUrl)
	if target == "" {
		target = strings.TrimSpace(app.DomainUrl)
	}
	checkedAt := time.Now().Format(time.RFC3339)
	if target == "" || (!strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://")) {
		return selfAppProbeResult{
			ID:        app.ID,
			Online:    false,
			CheckedAt: checkedAt,
			Error:     "no_probe_url",
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, selfAppProbeTimeout)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return selfAppProbeResult{
			ID:        app.ID,
			Online:    false,
			CheckedAt: checkedAt,
			Error:     "invalid_url",
		}
	}
	req.Header.Set("User-Agent", "Jasmine-SelfApp-Probe/1.0")
	req.Header.Set("Accept", "application/json, text/html;q=0.8, */*;q=0.5")

	resp, err := client.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return selfAppProbeResult{
			ID:        app.ID,
			Online:    false,
			LatencyMs: elapsed,
			CheckedAt: checkedAt,
			Error:     "unreachable",
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	// 2xx / 3xx / 401 / 403 均表示目标服务在线响应（兼容带登录保护或 Basic Auth 的自建服务）
	online := (resp.StatusCode >= 200 && resp.StatusCode < 400) || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden
	return selfAppProbeResult{
		ID:         app.ID,
		Online:     online,
		StatusCode: resp.StatusCode,
		LatencyMs:  elapsed,
		CheckedAt:  checkedAt,
	}
}

// Probe 服务端并发探测当前用户已配置的线上自研应用可用性（仅探测数据库中属于该用户的记录，避免任意 URL SSRF）
func (a *SelfApp) Probe(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	readOnly := base.GetCurrentVisitMode(c) == base.VISIT_MODE_PUBLIC

	req := selfAppProbeRequest{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil && err.Error() != "EOF" {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}

	query := global.Db.Order("sort ASC, id ASC").Where("user_id=?", userInfo.ID)
	if readOnly {
		query = query.Where("(is_private = ? OR is_private IS NULL)", false)
	}
	if len(req.Ids) > 0 {
		ids := req.Ids
		if len(ids) > maxSelfAppProbeCount {
			ids = ids[:maxSelfAppProbeCount]
		}
		query = query.Where("id IN ?", ids)
	}

	apps := []models.SelfApp{}
	if err := query.Find(&apps).Error; err != nil {
		apiReturn.ErrorDatabase(c, err.Error())
		return
	}

	probeTargets := make([]models.SelfApp, 0, len(apps))
	for _, app := range apps {
		if strings.TrimSpace(app.HealthUrl) != "" || strings.TrimSpace(app.DomainUrl) != "" {
			probeTargets = append(probeTargets, app)
			if len(probeTargets) >= maxSelfAppProbeCount {
				break
			}
		}
	}

	results := make([]selfAppProbeResult, len(probeTargets))
	client := selfAppProbeHTTPClientFactory()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, app := range probeTargets {
		wg.Add(1)
		go func(idx int, item models.SelfApp) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = probeSingleSelfApp(c.Request.Context(), client, item)
		}(i, app)
	}
	wg.Wait()

	apiReturn.SuccessListData(c, results, int64(len(results)))
}
