package buildinfo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/mod/semver"
)

const repository = "makisekuris/hakolink"

// RepositoryURL is the project's GitHub repository.
const RepositoryURL = "https://github.com/" + repository

// Update identifies a newer published release by its v-prefixed tag and release page.
type Update struct {
	Version string
	URL     string
}

// CheckUpdate finds the newest release for this build. Prerelease builds also
// see prereleases. It returns a zero Update when the current version is up to date.
func CheckUpdate(ctx context.Context) (Update, error) {
	return checkUpdate(ctx, http.DefaultClient, "v"+Version())
}

func checkUpdate(ctx context.Context, client *http.Client, current string) (Update, error) {
	if !semver.IsValid(current) {
		return Update{}, fmt.Errorf("invalid installed version %q", current)
	}
	includePrereleases := semver.Prerelease(current) != ""
	newest := current
	for page := 1; ; page++ {
		releases, more, err := releasePage(ctx, client, page)
		if err != nil {
			return Update{}, err
		}
		for _, r := range releases {
			if r.Tag == "" || r.Draft == nil || r.Prerelease == nil {
				return Update{}, errors.New("GitHub release is missing tag_name, draft or prerelease")
			}
			if *r.Draft || (!includePrereleases && (*r.Prerelease || semver.Prerelease(r.Tag) != "")) {
				continue
			}
			// x/mod also accepts v1 and v1.2. HakoLink tags have all three components.
			if strings.Count(r.Tag, ".") >= 2 && semver.Compare(r.Tag, newest) > 0 {
				newest = r.Tag
			}
		}
		if !more {
			break
		}
	}
	if newest == current {
		return Update{}, nil
	}
	return Update{Version: newest, URL: RepositoryURL + "/releases/tag/" + newest}, nil
}

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
}

func releasePage(ctx context.Context, client *http.Client, page int) ([]githubRelease, bool, error) {
	endpoint := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=100&page=%d", repository, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "HakoLink")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("GitHub releases returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, false, err
	}
	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, false, fmt.Errorf("decode GitHub releases: %w", err)
	}
	if releases == nil {
		return nil, false, errors.New("expected a GitHub releases array")
	}
	return releases, strings.Contains(resp.Header.Get("Link"), `rel="next"`), nil
}
