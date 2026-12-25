package release

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/TimurTurdyev/tim/internal/fetch"
)

const sumsFile = "checksums.txt"

// LatestURL: где спрашивать последний релиз; проверки подставляют свой адрес.
var LatestURL = "https://api.github.com/repos/TimurTurdyev/tim/releases/latest"

// Latest: последний релиз на GitHub.
func Latest(ctx context.Context) (Release, error) {
	var rel Release
	data, _, err := fetch.Bytes(ctx, LatestURL, 1<<20, http.Header{"Accept": {"application/vnd.github+json"}})
	if err != nil {
		return rel, err
	}
	if err := json.Unmarshal(data, &rel); err != nil {
		return rel, err
	}
	if rel.Tag == "" {
		return rel, errors.New("в ответе GitHub нет версии")
	}
	return rel, nil
}

// Sums: суммы архивов релиза из checksums.txt; ставить архив, которого в них нет, нельзя.
func Sums(ctx context.Context, rel Release) (map[string]string, error) {
	for _, a := range rel.Assets {
		if a.Name == sumsFile {
			body, _, err := fetch.Bytes(ctx, a.URL, 1<<20, nil)
			return ParseChecksums(bytes.NewReader(body)), err
		}
	}
	return nil, errors.New("в релизе нет " + sumsFile)
}
