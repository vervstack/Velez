package autoupgrade

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	tag100       = "1.0.0"
	tag102       = "1.0.2"
	tag103       = "1.0.3"
	tag120       = "1.2.0"
	tag121       = "1.2.1"
	tag179Rc     = "v1.7.9-rc"
	tag1711Rc    = "v1.7.11-rc"
	tag180Rc     = "v1.8.0-rc"
	tag130Rc2    = "1.3.0-rc.2"
	tag130Rc10   = "1.3.0-rc.10"
	tagV130      = "v1.3.0"
	tag150       = "1.5.0"
	tag200       = "2.0.0"
	tagV103      = "v1.0.3"
	tagLatest    = "latest"
	tagStable    = "stable"
	repoLocal    = "localhost:5000/e2e/app"
	repoNginx    = "nginx"
	repoRegistry = "ghcr.io/a/b"
)

func Test_PickTag_Scenarios(t *testing.T) {
	major := velez_api.AutoUpdateBumpLevel_MAJOR
	minor := velez_api.AutoUpdateBumpLevel_MINOR
	patch := velez_api.AutoUpdateBumpLevel_PATCH
	unspecified := velez_api.AutoUpdateBumpLevel_AUTO_UPDATE_BUMP_LEVEL_UNSPECIFIED

	allBumps := []string{tag103, tag150, tag200}
	noMajor := []string{tag103, tag150}
	patchOnly := []string{tag103}

	cases := []struct {
		name    string
		current string
		tags    []string
		level   velez_api.AutoUpdateBumpLevel
		want    string
		isMove  bool
	}{
		{"major level takes major bump", tag102, allBumps, major, tag200, true},
		{"minor level takes highest accepted", tag102, allBumps, minor, tag200, true},
		{"patch level takes highest accepted", tag102, allBumps, patch, tag200, true},
		{"major level skips minor and patch", tag102, noMajor, major, "", false},
		{"minor level takes minor bump", tag102, noMajor, minor, tag150, true},
		{"patch level takes minor bump", tag102, noMajor, patch, tag150, true},
		{"minor level skips patch only", tag102, patchOnly, minor, "", false},
		{"patch level takes patch bump", tag102, patchOnly, patch, tag103, true},
		{"unspecified level behaves as patch", tag102, patchOnly, unspecified, tag103, true},
		{"compares numerically", tag100, []string{"1.9.0", "1.10.0", tag120}, patch, "1.10.0", true},
		{"patch numerically beats lexical", tag102, []string{"1.0.9", "1.0.10"}, patch, "1.0.10", true},
		{"ignores latest short and build metadata tags", tag102,
			[]string{tagLatest, "2.0", "3", "1.0.3+build", tag103}, patch, tag103, true},
		{"only non-semver candidates means no move", tag102, []string{tagLatest, "2.0", "1.0.3+build"}, patch, "", false},
		{"prerelease patches compare numerically", tag179Rc,
			[]string{"v1.7.10-rc", tag1711Rc, tag179Rc}, patch, tag1711Rc, true},
		{"bare prerelease accepts newer stable", "1.7.9-rc", []string{"1.7.10-rc", "1.7.10"}, patch, "1.7.10", true},
		{"minor level skips prerelease patch", tag179Rc, []string{tag1711Rc}, minor, "", false},
		{"minor level accepts prerelease minor", tag179Rc, []string{tag180Rc}, minor, tag180Rc, true},
		{"major level skips prerelease minor", tag179Rc, []string{tag180Rc}, major, "", false},
		{"major level accepts prerelease major", tag179Rc, []string{"v2.0.0-rc"}, major, "v2.0.0-rc", true},
		{"current is already newest", tag103, []string{"1.0.1", tag103}, patch, "", false},
		{"older tags are ignored", tag200, []string{tag100, "1.9.9"}, patch, "", false},
		{"v-prefixed tags keep their original string", "v1.0.2", []string{tagV103, "v1.1.0"}, patch, "v1.1.0", true},
		{"v-prefixed current with bare candidates", "v1.0.2", []string{tag103}, patch, tag103, true},
		{"bare current with v-prefixed candidates", tag102, []string{tagV103}, patch, tagV103, true},
		{"legacy current empty takes last tag", "", []string{"a", "b", tagLatest}, major, tagLatest, true},
		{"legacy current non-semver takes last tag", tagLatest, []string{tag100, tagStable}, major, tagStable, true},
		{"legacy latest at end does not move", tagLatest, []string{tag100, tagLatest}, patch, "", false},
		{"legacy current equal to last tag does not move", tagStable, []string{tag100, tagStable}, patch, "", false},
		{"legacy with no tags does not move", "", nil, patch, "", false},
		{"semver current with no tags does not move", tag102, nil, patch, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, isMove := pickTag(tc.current, tc.tags, tc.level)

			require.Equal(t, tc.isMove, isMove)
			require.Equal(t, tc.want, got)
		})
	}
}

func Test_SplitImage_Scenarios(t *testing.T) {
	cases := []struct {
		name  string
		image string
		want  imageRef
	}{
		{"host with port and tag", "localhost:5000/e2e/app:1.0.0", imageRef{Repo: repoLocal, Tag: tag100}},
		{"host with port without tag", repoLocal, imageRef{Repo: repoLocal}},
		{"plain with tag", "nginx:1.2.3", imageRef{Repo: repoNginx, Tag: "1.2.3"}},
		{"plain without tag", repoNginx, imageRef{Repo: repoNginx}},
		{"registry host with tag", "ghcr.io/a/b:1.0.0", imageRef{Repo: repoRegistry, Tag: tag100}},
		{"registry host without tag", repoRegistry, imageRef{Repo: repoRegistry}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, splitImage(tc.image))
		})
	}
}

func Test_PickSelfUpgradeTag_Tracks(t *testing.T) {
	const tagV200 = "v2.0.0"

	patch := domain.SelfUpgradeTrackPatch
	minor := domain.SelfUpgradeTrackMinor
	rc := domain.SelfUpgradeTrackRc
	major := domain.SelfUpgradeTrackMajor

	cases := []struct {
		name    string
		current string
		tags    []string
		track   domain.SelfUpgradeTrack
		want    string
	}{
		{"major picks highest stable across majors", "v1.2.3", []string{tagV130, tagV200}, major, tagV200},
		{"major skips prerelease", "v1.2.3", []string{tagV200, "v3.0.0-rc.1"}, major, tagV200},
		{"major never downgrades", "v3.0.0", []string{"v2.9.9", "v1.9.9"}, major, ""},
		{"patch accepts patch", tag120, []string{tag121}, patch, tag121},
		{"patch accepts minor", tag120, []string{tag121, tagV130, "1.4.0-rc.2", tag200}, patch, tagV130},
		{"patch skips prerelease and major", tag120, []string{tag130Rc2, tag200}, patch, ""},
		{"minor skips patch and prerelease", tag120, []string{tag121, tag130Rc2, tag200}, minor, ""},
		{"minor accepts minor", tag120, []string{tag121, "1.3.0", tag200}, minor, "1.3.0"},
		{"rc accepts newer prerelease", tag120, []string{tag121, tag130Rc2, tag130Rc10, "2.0.0-rc.1"}, rc, tag130Rc10},
		{"rc takes stable on same version", tag130Rc2, []string{tagV130, "1.3.0-rc.3", tag200}, rc, tagV130},
		{"rc skips major", tag120, []string{tag200, "2.0.0-rc.1"}, rc, ""},
		{"untagged release is unknown", "latest", []string{tag121}, patch, ""},
		{"short semantic version is unknown", "1.2", []string{tag121}, rc, ""},
		{"older and equal releases are ignored", tag121, []string{tag120, "v1.2.1"}, patch, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, isMove := pickSelfUpgradeTag(tc.current, tc.tags, tc.track)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.want != "", isMove)
		})
	}
}
