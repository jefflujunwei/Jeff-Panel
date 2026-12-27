package models

import (
	"fmt"
	"strings"
)

const (
	MaxCloudBrowserInstances = 8
	CloudBrowserSealPurpose  = "cloud-browser-secret"
)

// CloudBrowserInstance stores a managed Jeff-Chrome / AnGe-Chrome cloud browser gateway node.
// Sealed secrets are encrypted with AES-256-GCM + instance-bound AAD and are never exported in backups.
type CloudBrowserInstance struct {
	BaseModel
	Name               string `gorm:"type:varchar(64);not null" json:"name"`
	RegionTag          string `gorm:"type:varchar(32)" json:"regionTag"`
	PublicURL          string `gorm:"type:varchar(255);not null" json:"publicUrl"`
	InternalURL        string `gorm:"type:varchar(255)" json:"internalUrl"`
	ApiSecretSealed    string `gorm:"type:text;not null" json:"-"`
	SecretPrefix       string `gorm:"type:varchar(16)" json:"secretPrefix"`
	SecretSuffix       string `gorm:"type:varchar(8)" json:"secretSuffix"`
	Enabled            bool   `gorm:"type:tinyint(1);default:1" json:"enabled"`
	IsDefault          bool   `gorm:"type:tinyint(1);default:0" json:"isDefault"`
	AllowUserUse       bool   `gorm:"type:tinyint(1);default:0" json:"allowUserUse"`
	SortOrder          int    `gorm:"type:int(11);default:0" json:"sortOrder"`
	InsecureSkipVerify bool   `gorm:"type:tinyint(1);default:0" json:"insecureSkipVerify"`
	AllowLoopback      bool   `gorm:"type:tinyint(1);default:0" json:"allowLoopback"`
	LastDriver         string `gorm:"type:varchar(32)" json:"lastDriver"`
	LastVersion        string `gorm:"type:varchar(32)" json:"lastVersion"`
	SingleTabMode      bool   `gorm:"type:tinyint(1);default:0" json:"singleTabMode"`
}

// SealAAD returns the immutable instance-scoped AAD string for secret sealing.
func (m *CloudBrowserInstance) SealAAD() string {
	return fmt.Sprintf("cloud-browser-instance-v1:%d", m.ID)
}

// ControlURL returns InternalURL when configured, otherwise falls back to PublicURL.
func (m *CloudBrowserInstance) ControlURL() string {
	if s := strings.TrimSpace(m.InternalURL); s != "" {
		return strings.TrimRight(s, "/")
	}
	return strings.TrimRight(strings.TrimSpace(m.PublicURL), "/")
}

// SecretMasked renders a display-safe secret mask without exposing secret bytes.
func (m *CloudBrowserInstance) SecretMasked() string {
	pref := strings.TrimSpace(m.SecretPrefix)
	suf := strings.TrimSpace(m.SecretSuffix)
	if pref == "" && suf == "" {
		return ""
	}
	if suf == "" {
		return pref + "••••"
	}
	return pref + "••••" + suf
}
