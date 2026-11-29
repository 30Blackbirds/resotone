package schema

import (
	"errors"

	"github.com/30blackbirds/resotone/internal/mediaembed"
)

// normalizeEmbed accepts what a client may write to a mediaEmbed field: a
// string (URL or iframe snippet) or the stored object, of which only `url` is
// read. It returns the object to store: {provider,id,url,options}.
func normalizeEmbed(v any) (map[string]any, error) {
	var input string
	switch t := v.(type) {
	case string:
		input = t
	case map[string]any:
		u, ok := t["url"].(string)
		if !ok {
			return nil, errors.New("a media embed object needs a url string")
		}
		input = u
	default:
		return nil, errors.New("a media embed must be a URL string or a {provider,id,url,options} object")
	}
	e, err := mediaembed.Normalize(input)
	if err != nil {
		return nil, err
	}
	options := make(map[string]any, len(e.Options))
	for k, val := range e.Options {
		options[k] = val
	}
	return map[string]any{"provider": e.Provider, "id": e.ID, "url": e.URL, "options": options}, nil
}
