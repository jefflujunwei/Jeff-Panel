package models

import "gorm.io/gorm"

// SelfApp 独立「我的自研应用」模型，与普通书签/收藏夹（ItemIcon）完全解耦
type SelfApp struct {
	BaseModel
	Title       string `gorm:"type:varchar(120)" json:"title"`
	Subtitle    string `gorm:"type:varchar(240)" json:"subtitle"`
	Category    string `gorm:"type:varchar(40)" json:"category"`
	Stack       string `gorm:"type:varchar(120)" json:"stack"`
	Icon        string `gorm:"type:varchar(120)" json:"icon"`
	AccentColor string `gorm:"type:varchar(32)" json:"accentColor"`
	DomainUrl   string `gorm:"type:varchar(500)" json:"domainUrl"`
	HealthUrl   string `gorm:"type:varchar(500)" json:"healthUrl"`
	VpsEndpoint string `gorm:"type:varchar(120)" json:"vpsEndpoint"`
	LocalPort   string `gorm:"type:varchar(64)" json:"localPort"`
	LocalUrl    string `gorm:"type:varchar(500)" json:"localUrl"`
	RepoUrl     string `gorm:"type:varchar(500)" json:"repoUrl"`
	RepoPrivate bool   `gorm:"type:tinyint(1);default:1" json:"repoPrivate"`
	DeployStage string `gorm:"type:varchar(32);default:'local'" json:"deployStage"` // online | vps | local | mobile
	Note        string `gorm:"type:text" json:"note"`
	Sort        int    `gorm:"type:int(11);default:0" json:"sort"`
	IsPrivate   bool   `gorm:"type:tinyint(1);default:0" json:"isPrivate"`
	UserId      uint   `gorm:"index" json:"userId"`
}

func (m *SelfApp) DeleteByUserId(db *gorm.DB, userId uint) error {
	return db.Delete(&SelfApp{}, "user_id=?", userId).Error
}

// DefaultSelfApps 返回首次升级或初始化时的默认自研应用矩阵（已上线域名、本地端口与独立 GitHub 仓库）
func DefaultSelfApps(userID uint) []SelfApp {
	return []SelfApp{
		{
			Title:       "爱茉莉 · Jeff-Board",
			Subtitle:    "个人云端导航主页与自研应用工作台",
			Category:    "导航中枢",
			Stack:       "Go · Vue 3 · SQLite",
			Icon:        "lucide:sparkles",
			AccentColor: "#0E8B67",
			DomainUrl:   "https://www.daoyaotu.cn",
			HealthUrl:   "https://www.daoyaotu.cn/",
			VpsEndpoint: "VPS :3005",
			LocalPort:   "3005",
			LocalUrl:    "http://127.0.0.1:3005",
			RepoUrl:     "https://github.com/jefflujunwei/Jeff-Panel",
			RepoPrivate: false,
			DeployStage: "online",
			Note:        "GHCR 自动构建镜像，当前主页即运行于此服务。",
			Sort:        1,
			UserId:      userID,
		},
		{
			Title:       "CHS-DRG 支付与 AI 运营平台 V3.0",
			Subtitle:    "95 项软测全闭环 · 16 卡门户 · 6 大指挥大屏",
			Category:    "医疗平台",
			Stack:       "Vue 3 · Node 22 · MySQL 8.4",
			Icon:        "lucide:activity",
			AccentColor: "#0284C7",
			DomainUrl:   "https://drg.daoyaotu.cn",
			HealthUrl:   "https://drg.daoyaotu.cn/api/health",
			VpsEndpoint: "VPS :9081",
			LocalPort:   "9019",
			LocalUrl:    "http://127.0.0.1:9019",
			RepoUrl:     "https://github.com/jefflujunwei/chs-drg-ai-unified",
			RepoPrivate: false,
			DeployStage: "online",
			Note:        "独立 MySQL 8.4 + Redis 容器栈，含 /portal 统一门户与 /bigscreen/drg-command。",
			Sort:        2,
			UserId:      userID,
		},
		{
			Title:       "伽林云多端经营数据大屏 V2.0",
			Subtitle:    "PC 工作台 · 飞书移动端 · 会议室大屏驾驶舱",
			Category:    "医疗平台",
			Stack:       "Vue 3 · FastAPI · MySQL 8.0",
			Icon:        "lucide:bar-chart-3",
			AccentColor: "#2563EB",
			DomainUrl:   "https://bi.daoyaotu.cn",
			HealthUrl:   "https://bi.daoyaotu.cn/api/health",
			VpsEndpoint: "VPS :8088",
			LocalPort:   "8000 / 5173",
			LocalUrl:    "http://127.0.0.1:8000",
			RepoUrl:     "https://github.com/jefflujunwei/galin-data-dashboard",
			RepoPrivate: true,
			DeployStage: "online",
			Note:        "已接入飞书工作台免登（/#/pc、/#/mobile、/#/screen）。",
			Sort:        3,
			UserId:      userID,
		},
		{
			Title:       "派序 veriday",
			Subtitle:    "个人轻手账日程 · PARA 项目 · 多端私有同步",
			Category:    "效率工具",
			Stack:       "React · Node · Electron · Android",
			Icon:        "lucide:calendar-check-2",
			AccentColor: "#16A34A",
			LocalPort:   "5173 / 8787",
			LocalUrl:    "http://127.0.0.1:5173",
			RepoUrl:     "https://github.com/jefflujunwei/veriday",
			RepoPrivate: false,
			DeployStage: "local",
			Note:        "Web 端 :5173，私有同步服务 :8787（已含 Docker Compose）。",
			Sort:        4,
			UserId:      userID,
		},
		{
			Title:       "Veripaic 维瑞派 · 患者管理中台",
			Subtitle:    "三池转化 · 医生记事本 · 企微医案协同",
			Category:    "医疗平台",
			Stack:       "React · Vite · Node",
			Icon:        "lucide:heart-pulse",
			AccentColor: "#0D9488",
			LocalPort:   "3000",
			LocalUrl:    "http://127.0.0.1:3000",
			RepoUrl:     "https://github.com/jefflujunwei/veripaic-platform",
			RepoPrivate: true,
			DeployStage: "local",
			Note:        "覆盖 PC 管理端、企微运营端、医护端 H5 与患者端 H5。",
			Sort:        5,
			UserId:      userID,
		},
		{
			Title:       "多模态健康延寿评估系统 v3.1",
			Subtitle:    "353 项参数 · 13 系统 BioAge · 双垂直智能体",
			Category:    "医疗平台",
			Stack:       "FastAPI · Vue 3 · SQLite",
			Icon:        "lucide:dna",
			AccentColor: "#7C3AED",
			LocalPort:   "8000 / 5173",
			LocalUrl:    "http://127.0.0.1:8000",
			RepoUrl:     "https://github.com/jefflujunwei/longevity-assessment-platform",
			RepoPrivate: true,
			DeployStage: "local",
			Note:        "已内置 Nginx 生产反代模板，支持 C 端 H5 与 PDF 合规报告。",
			Sort:        6,
			UserId:      userID,
		},
		{
			Title:       "RIMS · 口腔医院科研管理平台",
			Subtitle:    "科研全生命周期 · 四赛道评审 · 经费与成果闭环",
			Category:    "医疗平台",
			Stack:       "React 19 · Vite 6 · 零后端",
			Icon:        "lucide:microscope",
			AccentColor: "#4F46E5",
			LocalPort:   "3000",
			LocalUrl:    "http://127.0.0.1:3000",
			RepoUrl:     "https://github.com/jefflujunwei/RIMS",
			RepoPrivate: true,
			DeployStage: "local",
			Note:        "纯前端静态产物即可托管上云，极低内存占用。",
			Sort:        7,
			UserId:      userID,
		},
		{
			Title:       "浙大四院 · 肾盾 One 智慧专科",
			Subtitle:    "Core 血透监控 · Care 院外随访 · Pro 经营科研",
			Category:    "医疗平台",
			Stack:       "FastAPI · ES6 · SVG",
			Icon:        "lucide:shield-plus",
			AccentColor: "#D97706",
			LocalPort:   "8088",
			LocalUrl:    "http://127.0.0.1:8088",
			RepoUrl:     "https://github.com/jefflujunwei/zhesi-shendun-demo",
			RepoPrivate: true,
			DeployStage: "local",
			Note:        "零外网 CDN 依赖，轻量单进程 FastAPI 演示平台。",
			Sort:        8,
			UserId:      userID,
		},
		{
			Title:       "缓一缓 · 经前情绪管理",
			Subtitle:    "极浅雾感气象风 · 6 维打卡 · 3 分钟情绪急救",
			Category:    "个人应用",
			Stack:       "UniApp Vue 3 · H5 / 小程序",
			Icon:        "lucide:cloud-sun",
			AccentColor: "#EC4899",
			LocalPort:   "5173",
			LocalUrl:    "http://127.0.0.1:5173",
			RepoUrl:     "https://github.com/jefflujunwei/huanyihuan-pms",
			RepoPrivate: false,
			DeployStage: "local",
			Note:        "零后端本地优先，构建 H5 后可直接静态挂反代域名。",
			Sort:        9,
			UserId:      userID,
		},
		{
			Title:       "OA 销售流程助手看板",
			Subtitle:    "销售商机与合同审批 SOP · 本地实时进度看板",
			Category:    "效率工具",
			Stack:       "Node.js HTTP · SSE",
			Icon:        "lucide:clipboard-list",
			AccentColor: "#0EA5E9",
			LocalPort:   "3888",
			LocalUrl:    "http://127.0.0.1:3888",
			RepoUrl:     "https://github.com/jefflujunwei/oa-assistant",
			RepoPrivate: true,
			DeployStage: "local",
			Note:        "本地运行，与公司内网 OA 自动化流程及本地 SOP 协同。",
			Sort:        10,
			UserId:      userID,
		},
		{
			Title:       "差旅报销票据整理助手",
			Subtitle:    "多票种 RapidOCR 识别 · AI 查漏 · Excel/PDF 生成",
			Category:    "效率工具",
			Stack:       "FastAPI · RapidOCR · Edge App",
			Icon:        "lucide:receipt",
			AccentColor: "#F59E0B",
			LocalPort:   "18765",
			LocalUrl:    "http://127.0.0.1:18765",
			RepoUrl:     "https://github.com/jefflujunwei/invoice-organizer",
			RepoPrivate: false,
			DeployStage: "local",
			Note:        "依赖本机票据目录与 Excel 导出，建议常驻本地使用。",
			Sort:        11,
			UserId:      userID,
		},
		{
			Title:       "噜噜健身 · Lulu-Fitness",
			Subtitle:    "个人训练与饮食记录 · 阿里云百炼识图 · 安卓 APK",
			Category:    "个人应用",
			Stack:       "HTML5 · Kotlin APK · Actions",
			Icon:        "lucide:dumbbell",
			AccentColor: "#10B981",
			RepoUrl:     "https://github.com/jefflujunwei/Lulu-Fitness",
			RepoPrivate: true,
			DeployStage: "mobile",
			Note:        "推送代码后由 GitHub Actions 自动构建发布安卓 APK。",
			Sort:        12,
			UserId:      userID,
		},
	}
}
