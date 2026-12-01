// Package settings provides the postgres backend for storage.SettingsStorage -
// see internal/storage/storage.go.
package settings

import (
	"context"
	"database/sql"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/settings_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/whitelisted_images_queries"
)

type pgStorage struct {
	querier          *settings_queries.Queries
	whitelistQuerier *whitelisted_images_queries.Queries
}

func NewPg(db *sql.DB) storage.SettingsStorage {
	return &pgStorage{
		querier:          settings_queries.New(db),
		whitelistQuerier: whitelisted_images_queries.New(db),
	}
}

func (p *pgStorage) GetSettings(ctx context.Context) (domain.StoredSettings, error) {
	row, err := p.querier.GetSettings(ctx)
	if err != nil {
		return domain.StoredSettings{}, rerrors.Wrap(err, "error getting settings")
	}

	images, err := p.whitelistQuerier.ListWhitelistedImages(ctx)
	if err != nil {
		return domain.StoredSettings{}, rerrors.Wrap(err, "error listing whitelisted images")
	}

	repositories := make([]string, 0, len(images))
	for _, image := range images {
		repositories = append(repositories, image.Repository)
	}

	settings := fromRow(row)

	settings.WhitelistedImages = repositories

	return settings, nil
}

func (p *pgStorage) UpdateSettings(ctx context.Context, req domain.UpdateSettingsReq) (domain.StoredSettings, error) {
	params := settings_queries.UpsertSettingsParams{
		IsSysboxEnabled:          nullBool(req.IsSysboxEnabled),
		IsSysboxWhitelistIgnored: nullBool(req.IsSysboxWhitelistIgnored),
		IsAutoUpdateEnabled:      nullBool(req.IsAutoUpdateEnabled),
		IsSelfUpgradeEnabled:     nullBool(req.IsSelfUpgradeEnabled),
	}

	period := req.AutoUpdateCheckPeriodSeconds
	if period != nil {
		params.AutoUpdateCheckPeriodSeconds = sql.NullInt64{Int64: *period, Valid: true}
	}

	track := req.SelfUpgradeTrack
	if track != nil {
		params.SelfUpgradeTrack = sql.NullInt32{Int32: int32(*track), Valid: true}
	}

	row, err := p.querier.UpsertSettings(ctx, params)
	if err != nil {
		return domain.StoredSettings{}, rerrors.Wrap(err, "error upserting settings")
	}

	return fromRow(settings_queries.GetSettingsRow(row)), nil
}

func fromRow(row settings_queries.GetSettingsRow) domain.StoredSettings {
	return domain.StoredSettings{
		IsSysboxEnabled:          row.IsSysboxEnabled,
		IsSysboxWhitelistIgnored: row.IsSysboxWhitelistIgnored,
		IsAutoUpdateEnabled:      nullablePtr(row.IsAutoUpdateEnabled.Bool, row.IsAutoUpdateEnabled.Valid),
		AutoUpdateCheckPeriodSeconds: nullablePtr(
			row.AutoUpdateCheckPeriodSeconds.Int64, row.AutoUpdateCheckPeriodSeconds.Valid,
		),
		IsSelfUpgradeEnabled: nullablePtr(row.IsSelfUpgradeEnabled.Bool, row.IsSelfUpgradeEnabled.Valid),
		SelfUpgradeTrack: nullablePtr(
			domain.SelfUpgradeTrack(row.SelfUpgradeTrack.Int32), row.SelfUpgradeTrack.Valid,
		),
	}
}

func nullablePtr[T bool | int64 | domain.SelfUpgradeTrack](value T, isValid bool) *T {
	if !isValid {
		return nil
	}

	return &value
}

func nullBool(value *bool) sql.NullBool {
	if value == nil {
		return sql.NullBool{}
	}

	return sql.NullBool{Bool: *value, Valid: true}
}
