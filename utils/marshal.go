package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Marshal converts a nested map into a URL query string using the encoding
// style expected by the Microgen query API:
//
//   - keys are URL-escaped, so "$ne" becomes "%24ne";
//   - nesting is expressed with bracketed keys, e.g. name[%24ne]=Ega;
//   - top-level keys are not bracketed, e.g. %24limit=10;
//   - array elements keep the "[]" suffix, e.g. %24select[]=name&%24select[]=notes.
//
// Arbitrary Go values (structs, pointers, typed slices/maps, booleans, all
// integer and float kinds, nil, …) are normalised through encoding/json first,
// so callers can pass *options.FieldFilter-style structs directly without this
// package depending on the options package.
//
// An empty (or nil) map produces an empty string and a nil error. Unsupported
// values produce an error rather than a panic.
func Marshal(hash map[string]interface{}) (string, error) {
	if len(hash) == 0 {
		return "", nil
	}

	return buildNestedQuery(hash, "")
}

// buildNestedQuery normalises value and flattens it into a query string.
// prefix carries the already-encoded key path accumulated by the caller and is
// assumed to be URL-escaped already; callers outside this file should pass "".
func buildNestedQuery(value interface{}, prefix string) (string, error) {
	generic, err := normalize(value)
	if err != nil {
		return "", err
	}

	pairs, err := buildPairs(generic, prefix)
	if err != nil {
		return "", err
	}

	return strings.Join(pairs, "&"), nil
}

// normalize round-trips an arbitrary Go value through encoding/json so the
// builder only ever has to deal with the generic JSON value set: nil, bool,
// string, json.Number, []interface{}, and map[string]interface{}.
//
// HTML escaping is disabled so characters such as '&' survive verbatim, and
// numbers are decoded as json.Number so integer precision is preserved.
func normalize(value interface{}) (interface{}, error) {
	var buf bytes.Buffer

	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(&buf)
	decoder.UseNumber()

	var generic interface{}
	if err := decoder.Decode(&generic); err != nil {
		return nil, err
	}

	return generic, nil
}

// buildPairs recursively walks a generic JSON value and returns the flattened
// "key=value" fragments. prefix is the encoded key path accumulated so far.
func buildPairs(value interface{}, prefix string) ([]string, error) {
	switch v := value.(type) {
	case map[string]interface{}:
		pairs := make([]string, 0, len(v))
		for key, child := range v {
			childPrefix := url.QueryEscape(key)
			if prefix != "" {
				childPrefix = prefix + "[" + childPrefix + "]"
			}

			sub, err := buildPairs(child, childPrefix)
			if err != nil {
				return nil, err
			}
			pairs = append(pairs, sub...)
		}
		return pairs, nil

	case []interface{}:
		pairs := make([]string, 0, len(v))
		for _, item := range v {
			sub, err := buildPairs(item, prefix+"[]")
			if err != nil {
				return nil, err
			}
			pairs = append(pairs, sub...)
		}
		return pairs, nil

	case string:
		return encodeScalar(prefix, v)

	case json.Number:
		return encodeScalar(prefix, v.String())

	case bool:
		return encodeScalar(prefix, strconv.FormatBool(v))

	case nil:
		// A JSON null has no textual value; emit an empty parameter
		// (e.g. "$lookup=") so the result stays a valid query string.
		return encodeScalar(prefix, "")

	default:
		return nil, fmt.Errorf("utils: unsupported value type %T", value)
	}
}

// encodeScalar renders a leaf "key=value" pair. A scalar without an enclosing
// key (empty prefix) cannot be represented and is rejected.
func encodeScalar(prefix, value string) ([]string, error) {
	if prefix == "" {
		return nil, fmt.Errorf("utils: cannot encode scalar value %q without a key", value)
	}

	return []string{prefix + "=" + url.QueryEscape(value)}, nil
}
