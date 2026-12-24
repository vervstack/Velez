package webserver_api_impl

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

type DnsChallengeService interface {
	GetInstance(ctx context.Context, name string) (domain.DmsInstance, error)
	ListZones(ctx context.Context, instance string) ([]domain.DmsZone, error)
	ListRecords(ctx context.Context, instance, zone string) ([]domain.DnsRecord, error)
	CreateRecord(ctx context.Context, instance string, record domain.DnsRecord) (domain.DnsRecord, error)
	DeleteRecord(ctx context.Context, instance, zone, id string) error
}
type dnsCronLister interface {
	ListCronJobs(ctx context.Context, req *pb.ListCronJobs_Request) (*pb.ListCronJobs_Response, error)
}
type dnsHook struct {
	dms  DnsChallengeService
	cron dnsCronLister
}

const (
	dnsMinLabels       = 2
	dnsMaxRequestBytes = 4096
	dnsChallengeTTL    = 120
)

type hookRequest struct {
	Action     string `json:"action"`
	Domain     string `json:"domain"`
	Validation string `json:"validation"`
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func validDnsName(name string) bool {
	if len(name) > 253 || len(name) == 0 {
		return false
	}

	parts := strings.Split(name, ".")
	if len(parts) < dnsMinLabels {
		return false
	}

	for _, part := range parts {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}

	return true
}

func (h *dnsHook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}

	if h.dms == nil || h.cron == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)

		return
	}

	job, err := h.authorize(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)

		return
	}

	if job == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)

		return
	}

	var input hookRequest

	err = json.NewDecoder(http.MaxBytesReader(w, r.Body, dnsMaxRequestBytes)).Decode(&input)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)

		return
	}

	input.Domain = strings.ToLower(strings.TrimSuffix(input.Domain, "."))
	if !validDnsName(input.Domain) || input.Validation == "" ||
		(input.Action != "present" && input.Action != "cleanup") || !allowedDomain(job, input.Domain) {
		http.Error(w, "invalid challenge", http.StatusBadRequest)

		return
	}

	instance := job.GetEnv()["VELEZ_DNS_DMS_INSTANCE"]

	zones, err := h.dms.ListZones(r.Context(), instance)
	if err != nil {
		http.Error(w, "DNS provider error", http.StatusBadGateway)

		return
	}

	zone := matchingZone(zones, input.Domain)
	if zone == nil {
		http.Error(w, "no DNS zone for "+input.Domain, http.StatusBadRequest)

		return
	}

	err = h.apply(r.Context(), instance, zone.ID, input)
	if err != nil {
		http.Error(w, "DNS provider error", http.StatusBadGateway)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (h *dnsHook) authorize(ctx context.Context, authorization string) (*pb.CronJob, error) {
	token := strings.TrimSpace(authorization)
	if after, ok := strings.CutPrefix(token, "Bearer "); ok {
		token = strings.TrimSpace(after)
	}

	if token == "" {
		return nil, nil
	}

	digest := sha256.Sum256([]byte(token))
	req := &pb.ListCronJobs_Request{}

	jobs, err := h.cron.ListCronJobs(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	for _, job := range jobs.GetCronJobs() {
		env := job.GetEnv()
		stored, decodeErr := hex.DecodeString(env["VELEZ_DNS_HOOK_TOKEN_SHA256"])

		if decodeErr == nil && env["VELEZ_DNS_HOOK_ENABLED"] == "1" && !job.GetIsDisabled() &&
			hmac.Equal(digest[:], stored) {
			return job, nil
		}
	}

	return nil, nil
}

func allowedDomain(job *pb.CronJob, name string) bool {
	return slices.Contains(strings.Split(job.GetEnv()["VELEZ_DNS_ALLOWED_DOMAINS"], ","), name)
}

func matchingZone(zones []domain.DmsZone, name string) *domain.DmsZone {
	var best *domain.DmsZone

	size := 0

	for i := range zones {
		zone := strings.ToLower(strings.TrimSuffix(zones[i].Name, "."))
		if len(zone) > size && (name == zone || strings.HasSuffix(name, "."+zone)) {
			best = &zones[i]
			size = len(zone)
		}
	}

	return best
}
func (h *dnsHook) apply(ctx context.Context, instance, zoneID string, input hookRequest) error {
	records, err := h.dms.ListRecords(ctx, instance, zoneID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	name := "_acme-challenge." + input.Domain
	found := false

	for _, record := range records {
		if !strings.EqualFold(record.Type, "TXT") || !strings.EqualFold(strings.TrimSuffix(record.Name, "."), name) ||
			strings.Trim(record.Content, `"`) != strings.Trim(input.Validation, `"`) {
			continue
		}

		found = true

		if input.Action == "cleanup" {
			err = h.dms.DeleteRecord(ctx, instance, zoneID, record.ID)
			if err != nil {
				return rerrors.Wrap(err)
			}
		}
	}

	if input.Action == "present" && !found {
		record := domain.DnsRecord{ZoneID: zoneID, Type: "TXT", Name: name,
			Content: input.Validation, TTL: dnsChallengeTTL, Proxied: false}

		_, err = h.dms.CreateRecord(ctx, instance, record)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}
