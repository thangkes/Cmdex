package webdex

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Decoder operations.
const (
	OpBase64Enc = "b64-enc"
	OpBase64Dec = "b64-dec"
	OpURLEnc    = "url-enc"
	OpURLDec    = "url-dec"
	OpHTMLEnc   = "html-enc"
	OpHTMLDec   = "html-dec"
	OpHexEnc    = "hex-enc"
	OpHexDec    = "hex-dec"
	OpJWT       = "jwt"
)

// MaxDecode is the longest text the decoder takes.
const MaxDecode = 1 << 20

// Decoded is the decoder's answer: the text, and notes about it (binary
// shown as hex, a token's dates, a signature not checked).
type Decoded struct {
	Text  string   `json:"text"`
	Notes []string `json:"notes"`
}

// Transform applies op to text. Nothing is sent anywhere.
func Transform(op, text string) (Decoded, error) {
	if len(text) > MaxDecode {
		return Decoded{}, errors.New("too long for the decoder (more than 1 MB)")
	}
	switch op {
	case OpBase64Enc:
		return Decoded{Text: base64.StdEncoding.EncodeToString([]byte(text))}, nil
	case OpBase64Dec:
		b, err := unbase64(text)
		if err != nil {
			return Decoded{}, errors.New("not Base64")
		}
		return bytesOut(b), nil
	case OpURLEnc:
		return Decoded{Text: url.QueryEscape(text)}, nil
	case OpURLDec:
		s, err := url.QueryUnescape(strings.TrimSpace(text))
		if err != nil {
			if s, err = url.PathUnescape(strings.TrimSpace(text)); err != nil {
				return Decoded{}, errors.New("not URL-encoded (a % is not followed by two hex digits)")
			}
		}
		return Decoded{Text: s}, nil
	case OpHTMLEnc:
		return Decoded{Text: html.EscapeString(text)}, nil
	case OpHTMLDec:
		return Decoded{Text: html.UnescapeString(text)}, nil
	case OpHexEnc:
		return Decoded{Text: hex.EncodeToString([]byte(text))}, nil
	case OpHexDec:
		s := strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "", "0x", "", "\\x", "", ":", "").Replace(text)
		b, err := hex.DecodeString(s)
		if err != nil {
			return Decoded{}, errors.New("not hex")
		}
		return bytesOut(b), nil
	case OpJWT:
		return decodeJWT(text)
	}
	return Decoded{}, fmt.Errorf("unknown operation %q", op)
}

// unbase64 accepts standard and URL alphabets, with or without padding.
func unbase64(text string) ([]byte, error) {
	s := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, text)
	s = strings.TrimRight(s, "=")
	if strings.ContainsAny(s, "-_") {
		return base64.RawURLEncoding.DecodeString(s)
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// bytesOut shows b as text, or as a hex dump when it is not text.
func bytesOut(b []byte) Decoded {
	if utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 {
		return Decoded{Text: string(b)}
	}
	return Decoded{Text: hex.Dump(b), Notes: []string{"binary"}}
}

func decodeJWT(text string) (Decoded, error) {
	tok := strings.TrimSpace(text)
	tok = strings.TrimPrefix(tok, "Bearer ")
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return Decoded{}, errors.New("not a JWT (three parts separated by dots)")
	}
	var out strings.Builder
	var notes []string
	var claims map[string]any
	for i, name := range []string{"header", "payload"} {
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[i], "="))
		if err != nil {
			return Decoded{}, fmt.Errorf("the JWT %s is not Base64url", name)
		}
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			return Decoded{}, fmt.Errorf("the JWT %s is not JSON", name)
		}
		pretty, _ := json.MarshalIndent(v, "", "  ")
		fmt.Fprintf(&out, "// %s\n%s\n\n", name, pretty)
		if i == 0 {
			if alg, _ := v["alg"].(string); strings.EqualFold(alg, "none") {
				notes = append(notes, "alg-none")
			}
		} else {
			claims = v
		}
	}
	now := time.Now()
	for _, k := range []string{"iat", "nbf", "exp"} {
		f, ok := claims[k].(float64)
		if !ok {
			continue
		}
		at := time.Unix(int64(f), 0).UTC()
		fmt.Fprintf(&out, "// %s = %s\n", k, at.Format("2006-01-02 15:04:05 UTC"))
		if k == "exp" && at.Before(now) {
			notes = append(notes, "expired")
		}
	}
	if parts[2] == "" {
		notes = append(notes, "unsigned")
	}
	notes = append(notes, "not-verified")
	return Decoded{Text: strings.TrimRight(out.String(), "\n"), Notes: notes}, nil
}
