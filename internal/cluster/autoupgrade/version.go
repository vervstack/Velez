package autoupgrade

import (
	"regexp"
	"strings"

	"golang.org/x/mod/semver"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	releaseVersionDots = 2
)

var strictSemverPattern = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

type imageRef struct {
	Repo string
	Tag  string
}

func splitImage(image string) imageRef {
	colonIndex := strings.LastIndex(image, ":")
	slashIndex := strings.LastIndex(image, "/")

	if colonIndex == -1 || colonIndex < slashIndex {
		return imageRef{Repo: image}
	}

	return imageRef{
		Repo: image[:colonIndex],
		Tag:  image[colonIndex+1:],
	}
}

// pickTag returns the tag to move to and whether to move at all.
func pickTag(currentTag string, tags []string, level velez_api.AutoUpdateBumpLevel) (string, bool) {
	if !isStrictSemver(currentTag) {
		return pickLegacyTag(currentTag, tags)
	}

	current := toSemver(currentTag)

	bestTag := ""
	best := ""

	for _, tag := range tags {
		if !isStrictSemver(tag) {
			continue
		}

		candidate := toSemver(tag)
		if semver.Compare(candidate, current) <= 0 {
			continue
		}

		if !isBumpAccepted(current, candidate, level) {
			continue
		}

		if best == "" || semver.Compare(candidate, best) > 0 {
			best = candidate
			bestTag = tag
		}
	}

	return bestTag, bestTag != ""
}

func pickLegacyTag(currentTag string, tags []string) (string, bool) {
	if len(tags) == 0 {
		return "", false
	}

	last := tags[len(tags)-1]
	if last == currentTag {
		return "", false
	}

	return last, true
}

func isBumpAccepted(current, candidate string, level velez_api.AutoUpdateBumpLevel) bool {
	isMajorBump := semver.Major(candidate) != semver.Major(current)
	if isMajorBump {
		return true
	}

	isMinorBump := semver.MajorMinor(candidate) != semver.MajorMinor(current)

	switch level {
	case velez_api.AutoUpdateBumpLevel_MAJOR:
		return false
	case velez_api.AutoUpdateBumpLevel_MINOR:
		return isMinorBump
	default:
		return true
	}
}

func isStrictSemver(tag string) bool {
	return strictSemverPattern.MatchString(tag)
}

func toSemver(tag string) string {
	if strings.HasPrefix(tag, "v") {
		return tag
	}

	return "v" + tag
}

func pickSelfUpgradeTag(currentTag string, tags []string, track domain.SelfUpgradeTrack) (string, bool) {
	current, isValid := parseSelfUpgradeTag(currentTag)
	if !isValid {
		return "", false
	}

	bestTag, best := "", current

	for _, tag := range tags {
		candidate, isValid := parseSelfUpgradeTag(tag)
		if !isValid || semver.Major(candidate) != semver.Major(current) || semver.Compare(candidate, best) <= 0 {
			continue
		}

		if track != domain.SelfUpgradeTrackRc && semver.Prerelease(candidate) != "" {
			continue
		}

		if track == domain.SelfUpgradeTrackMinor && semver.MajorMinor(candidate) == semver.MajorMinor(current) {
			continue
		}

		bestTag, best = tag, candidate
	}

	return bestTag, bestTag != ""
}

func parseSelfUpgradeTag(tag string) (string, bool) {
	version := toSemver(tag)
	// x/mod accepts shortened stable versions. A Docker release tag must include the patch number.
	core, _, _ := strings.Cut(version, "-")

	isFullVersion := strings.Count(core, ".") == releaseVersionDots

	return version, isFullVersion && semver.IsValid(version) && semver.Build(version) == ""
}
