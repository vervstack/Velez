package domain

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	DindMTLSDaemonCommand = "-H tcp://0.0.0.0:2375 --tlsverify --tlscacert=/etc/docker/certs/ca.pem " +
		"--tlscert=/etc/docker/certs/server-cert.pem --tlskey=/etc/docker/certs/server-key.pem"
	maxDindExposedPorts = 500
	maxDindPortNumber   = 65535
	dindSocketPort      = 2375
	rangeParts          = 2
)

var errInvalidDindPortRange = rerrors.New("invalid DinD port range")

func ExpandDindPorts(ranges []*velez_api.DindPortRange, socketPort *uint32) ([]uint32, string) {
	seen := make(map[uint32]bool)
	ports := make([]uint32, 0)

	for _, r := range ranges {
		from, to := r.GetFromPort(), r.GetToPort()
		if from == 0 || to > maxDindPortNumber || from > to {
			return nil, "ports must be between 1 and 65535 and ranges must be ordered"
		}

		if uint64(len(ports))+uint64(to-from)+1 > maxDindExposedPorts {
			return nil, "a DinD may expose at most 500 ports"
		}

		for p := from; p <= to; p++ {
			if seen[p] {
				return nil, "port ranges overlap"
			}

			seen[p] = true
			ports = append(ports, p)
		}
	}

	if socketPort != nil && *socketPort != 0 {
		if *socketPort > maxDindPortNumber {
			return nil, "socket port must be between 1 and 65535"
		}

		if seen[*socketPort] {
			return nil, "socket port overlaps a port range"
		}
	}

	return ports, ""
}

func BuildDindPublishedPorts(ranges []*velez_api.DindPortRange, exposed bool, host uint32) ([]*velez_api.Port, string) {
	var socket *uint32

	if exposed {
		socket = &host
	}

	expanded, reason := ExpandDindPorts(ranges, socket)
	if reason != "" {
		return nil, reason
	}

	slices.Sort(expanded)

	var ports []*velez_api.Port

	for _, p := range expanded {
		hostP := p
		port := &velez_api.Port{ServicePortNumber: p, Protocol: velez_api.Port_tcp, ExposedTo: &hostP}

		ports = append(ports, port)
	}

	if exposed {
		port := &velez_api.Port{ServicePortNumber: dindSocketPort, Protocol: velez_api.Port_tcp}

		if host != 0 {
			hostP := host

			port.ExposedTo = &hostP
		}

		ports = append(ports, port)
	}

	return ports, ""
}

func FormatDindPortRanges(ranges []*velez_api.DindPortRange) string {
	parts := append([]*velez_api.DindPortRange(nil), ranges...)
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].GetFromPort() == parts[j].GetFromPort() {
			return parts[i].GetToPort() < parts[j].GetToPort()
		}

		return parts[i].GetFromPort() < parts[j].GetFromPort()
	})

	result := make([]string, 0, len(parts))
	for _, r := range parts {
		a := strconv.FormatUint(uint64(r.GetFromPort()), 10)
		if r.GetFromPort() != r.GetToPort() {
			a += "-" + strconv.FormatUint(uint64(r.GetToPort()), 10)
		}

		result = append(result, a)
	}

	return strings.Join(result, ",")
}
func ParseDindPortRanges(s string) ([]*velez_api.DindPortRange, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}

	var result []*velez_api.DindPortRange

	for part := range strings.SplitSeq(s, ",") {
		fields := strings.Split(part, "-")
		if len(fields) > rangeParts {
			return nil, rerrors.Wrap(errInvalidDindPortRange)
		}

		a, err := strconv.ParseUint(strings.TrimSpace(fields[0]), 10, 32)
		if err != nil {
			return nil, rerrors.Wrap(errInvalidDindPortRange)
		}

		b := a
		if len(fields) == rangeParts {
			b, err = strconv.ParseUint(strings.TrimSpace(fields[1]), 10, 32)
			if err != nil {
				return nil, rerrors.Wrap(errInvalidDindPortRange)
			}
		}

		result = append(result, &velez_api.DindPortRange{FromPort: uint32(a), ToPort: uint32(b)})
	}

	_, reason := ExpandDindPorts(result, nil)
	if reason != "" {
		return nil, rerrors.Wrap(errInvalidDindPortRange)
	}

	return result, nil
}
func DindExposureLabels(exposed bool, host uint32, ranges []*velez_api.DindPortRange) map[string]string {
	result := map[string]string{labels.DindSocketExposedLabel: strconv.FormatBool(exposed)}
	if exposed {
		result[labels.DindSocketHostPortLabel] = strconv.FormatUint(uint64(host), 10)
	}

	if len(ranges) > 0 {
		result[labels.DindPortRangesLabel] = FormatDindPortRanges(ranges)
	}

	return result
}
func ParseDindExposureLabels(l map[string]string) (bool, uint32, []*velez_api.DindPortRange) {
	exposed, _ := strconv.ParseBool(l[labels.DindSocketExposedLabel])
	host, _ := strconv.ParseUint(l[labels.DindSocketHostPortLabel], 10, 32)
	ranges, _ := ParseDindPortRanges(l[labels.DindPortRangesLabel])

	return exposed, uint32(host), ranges
}
