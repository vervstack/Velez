package domain

type SelfUpgradeTrack int32

const (
	SelfUpgradeTrackPatch SelfUpgradeTrack = 0
	SelfUpgradeTrackMinor SelfUpgradeTrack = 1
	SelfUpgradeTrackRc    SelfUpgradeTrack = 2
	SelfUpgradeTrackMajor SelfUpgradeTrack = 3
)

type Settings struct {
	IsSysboxEnabled              bool
	IsSysboxWhitelistIgnored     bool
	IsAutoUpdateEnabled          bool
	AutoUpdateCheckPeriodSeconds int64
	IsSelfUpgradeEnabled         bool
	SelfUpgradeTrack             SelfUpgradeTrack

	// WhitelistedImages are the user-added repositories allowed to run with elevated access; read-only here,
	// managed through storage.WhitelistStorage.
	WhitelistedImages []string
}

type DaemonConfig struct {
	IsMounted bool
	Content   string
}

type UpdateSettingsReq struct {
	IsSysboxEnabled              *bool
	IsSysboxWhitelistIgnored     *bool
	IsAutoUpdateEnabled          *bool
	AutoUpdateCheckPeriodSeconds *int64
	IsSelfUpgradeEnabled         *bool
	SelfUpgradeTrack             *SelfUpgradeTrack
}

// StoredSettings preserves unset auto-update values so config can seed them on each boot.
type StoredSettings struct {
	IsSysboxEnabled              bool
	IsSysboxWhitelistIgnored     bool
	IsAutoUpdateEnabled          *bool
	AutoUpdateCheckPeriodSeconds *int64
	IsSelfUpgradeEnabled         *bool
	SelfUpgradeTrack             *SelfUpgradeTrack
	WhitelistedImages            []string
}

func (s StoredSettings) SysboxSettings() Settings {
	return Settings{
		IsSysboxEnabled:          s.IsSysboxEnabled,
		IsSysboxWhitelistIgnored: s.IsSysboxWhitelistIgnored,
		WhitelistedImages:        s.WhitelistedImages,
	}
}
