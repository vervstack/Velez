package local_state

import (
	"go.vervstack.ru/Velez/internal/domain"
)

type Settings struct {
	IsSysboxEnabled              bool                                 `json:"IsSysboxEnabled"`
	IsSysboxWhitelistIgnored     bool                                 `json:"IsSysboxWhitelistIgnored"`
	IsAutoUpdateEnabled          *bool                                `json:"IsAutoUpdateEnabled,omitempty"`
	AutoUpdateCheckPeriodSeconds *int64                               `json:"AutoUpdateCheckPeriodSeconds,omitempty"`
	IsSelfUpgradeEnabled         *bool                                `json:"IsSelfUpgradeEnabled,omitempty"`
	ObservabilityConfig          *domain.ObservabilityConfig          `json:"ObservabilityConfig,omitempty"`
	ObservabilityOverrides       domain.ServiceObservabilityOverrides `json:"ObsOverrides,omitempty"`
	SelfUpgradeTrack             *domain.SelfUpgradeTrack             `json:"SelfUpgradeTrack,omitempty"`
}
