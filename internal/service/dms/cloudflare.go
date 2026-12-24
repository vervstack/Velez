package dms

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/cloudflare"
	"go.vervstack.ru/Velez/internal/domain"
)

type CloudflareEngine struct{ client *cloudflare.Client }

var _ Engine = (*CloudflareEngine)(nil)

func NewCloudflareEngine(client *cloudflare.Client) *CloudflareEngine {
	if client == nil {
		client = cloudflare.NewClient("", nil)
	}

	return &CloudflareEngine{client: client}
}
func NewDefaultCloudflareEngine() *CloudflareEngine { return NewCloudflareEngine(nil) }
func (c *CloudflareEngine) ValidateToken(ctx context.Context, token string) ([]domain.DmsZone, error) {
	_, err := c.client.VerifyToken(ctx, token)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	zones, err := c.ListZones(ctx, token)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return zones, nil
}
func (c *CloudflareEngine) ListZones(ctx context.Context, token string) ([]domain.DmsZone, error) {
	zones, err := c.client.ListZones(ctx, token)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result := make([]domain.DmsZone, 0, len(zones))
	for _, z := range zones {
		account := z.Account.Name
		if account == "" {
			account = z.Account.ID
		}

		result = append(result, domain.DmsZone{ID: z.ID, Name: z.Name, Account: account})
	}

	return result, nil
}
func fromCloudflare(r cloudflare.Record) domain.DnsRecord {
	return domain.DnsRecord{
		ID:      r.ID,
		ZoneID:  r.ZoneID,
		Type:    r.Type,
		Name:    r.Name,
		Content: r.Content,
		TTL:     r.TTL,
		Proxied: r.Proxied,
	}
}
func toCloudflare(r domain.DnsRecord) cloudflare.Record {
	return cloudflare.Record{
		ID:      r.ID,
		ZoneID:  r.ZoneID,
		Type:    r.Type,
		Name:    r.Name,
		Content: r.Content,
		TTL:     r.TTL,
		Proxied: r.Proxied,
	}
}
func (c *CloudflareEngine) ListRecords(ctx context.Context, token, zoneID string) ([]domain.DnsRecord, error) {
	records, err := c.client.ListRecords(ctx, token, zoneID, "", "")
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result := make([]domain.DnsRecord, 0, len(records))
	for _, r := range records {
		result = append(result, fromCloudflare(r))
	}

	return result, nil
}
func (c *CloudflareEngine) CreateRecord(
	ctx context.Context,
	token string,
	rec domain.DnsRecord,
) (domain.DnsRecord, error) {
	result, err := c.client.CreateRecord(ctx, token, toCloudflare(rec))
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	return fromCloudflare(result), nil
}
func (c *CloudflareEngine) UpdateRecord(
	ctx context.Context,
	token string,
	rec domain.DnsRecord,
) (domain.DnsRecord, error) {
	result, err := c.client.UpdateRecord(ctx, token, toCloudflare(rec))
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	return fromCloudflare(result), nil
}
func (c *CloudflareEngine) DeleteRecord(ctx context.Context, token, zoneID, recordID string) error {
	err := c.client.DeleteRecord(ctx, token, zoneID, recordID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
