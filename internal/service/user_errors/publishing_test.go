package user_errors

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func Test_ValidatePublishedPort(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		published *bool
		port      *uint32
		want      error
	}{
		{name: "legacy auto"},
		{name: "legacy explicit", port: proto.Uint32(5432)},
		{name: "off", published: proto.Bool(false)},
		{name: "auto", published: proto.Bool(true)},
		{name: "minimum", published: proto.Bool(true), port: proto.Uint32(1)},
		{name: "maximum", published: proto.Bool(true), port: proto.Uint32(65535)},
		{name: "off with port", published: proto.Bool(false), port: proto.Uint32(5432), want: ErrPublishPortDisabled},
		{name: "off with explicit zero", published: proto.Bool(false), port: proto.Uint32(0), want: ErrPublishPortDisabled},
		{name: "zero", published: proto.Bool(true), port: proto.Uint32(0), want: ErrPublishPortInvalid},
		{name: "above maximum", published: proto.Bool(true), port: proto.Uint32(65536), want: ErrPublishPortInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, ValidatePublishedPort(tc.published, tc.port), tc.want)
		})
	}
}
