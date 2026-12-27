package dinds

import (
	"slices"
)

const (
	maxDindPorts           = 500
	invalidPortRangeReason = "ports must be between 1 and 65535 and ranges must be ordered"
)

type portRange struct {
	from uint32
	to   uint32
}

// expandPorts validates the requested TCP mappings before any Docker work.
func expandPorts(ranges []portRange, socketPort *uint32) ([]uint32, string) {
	seen := make(map[uint32]struct{})
	ports := make([]uint32, 0)

	for _, interval := range ranges {
		if interval.from == 0 || interval.to > 65535 || interval.from > interval.to {
			return nil, invalidPortRangeReason
		}

		if uint64(len(ports))+uint64(interval.to-interval.from)+1 > maxDindPorts {
			return nil, "a DinD may expose at most 500 ports"
		}

		for port := interval.from; port <= interval.to; port++ {
			if _, ok := seen[port]; ok {
				return nil, "port ranges overlap"
			}

			seen[port] = struct{}{}
			ports = append(ports, port)
		}
	}

	if socketPort != nil {
		if *socketPort == 0 || *socketPort > 65535 {
			return nil, "socket port must be between 1 and 65535"
		}

		if _, ok := seen[*socketPort]; ok {
			return nil, "socket port overlaps a port range"
		}
	}

	return ports, ""
}

// occupiedRequestedPorts returns each requested port that is already claimed.
func occupiedRequestedPorts(requested, occupied, otherDinds []uint32) []uint32 {
	busy := make(map[uint32]struct{}, len(occupied)+len(otherDinds))
	for _, port := range occupied {
		busy[port] = struct{}{}
	}

	for _, port := range otherDinds {
		busy[port] = struct{}{}
	}

	result := make([]uint32, 0)

	for _, port := range requested {
		if _, ok := busy[port]; ok {
			result = append(result, port)
			delete(busy, port)
		}
	}

	slices.Sort(result)

	return result
}

func subtractPorts(occupied, remove []uint32) []uint32 {
	removed := make(map[uint32]struct{}, len(remove))
	for _, port := range remove {
		removed[port] = struct{}{}
	}

	result := make([]uint32, 0, len(occupied))
	for _, port := range occupied {
		if _, found := removed[port]; !found {
			result = append(result, port)
		}
	}

	return result
}
