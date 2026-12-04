package jsav

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Span locates a JSON value inside raw UTF-8 JSON bytes [Start, End).
type Span struct {
	Start int
	End   int
}

// FindJSONValueSpan locates the byte span [Start, End) of a dot-separated JSON path
// (object keys and array indices) inside raw UTF-8 JSON bytes.
func FindJSONValueSpan(body []byte, dotPath string) (Span, error) {
	if dotPath == "" {
		pos := skipWS(body, 0)
		end, err := scanJSONValueEnd(body, pos)
		if err != nil {
			return Span{}, err
		}
		return Span{Start: pos, End: end}, nil
	}
	return locatePathSpan(body, strings.Split(dotPath, "."))
}

// GetJSONPath extracts the formatted value at a dot-separated JSON path (supporting object keys and array indices).
func GetJSONPath(body []byte, dotPath string) (string, error) {
	if dotPath == "" {
		return strings.TrimSpace(string(body)), nil
	}
	sp, err := locatePathSpan(body, strings.Split(dotPath, "."))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body[sp.Start:sp.End])), nil
}

// EditJSONPathStrict behaves like EditJSONPath, but refuses replacing an existing value with a different JSON type
// (e.g. replacing a number with a string or boolean, or an object with a scalar) — prevents corrupting GTA VI schemas (G21).
func EditJSONPathStrict(body []byte, dotPath, valueJSON string, createMissing bool) (updated []byte, oldVal any, newVal any, err error) {
	if dotPath == "" {
		return nil, nil, nil, fmt.Errorf("dot path cannot be empty")
	}
	var trimmedVal bytes.Buffer
	if err := json.Compact(&trimmedVal, []byte(valueJSON)); err != nil {
		return nil, nil, nil, fmt.Errorf("invalid replacement JSON %q: %w", valueJSON, err)
	}
	decNew := json.NewDecoder(bytes.NewReader(trimmedVal.Bytes()))
	decNew.UseNumber()
	if err := decNew.Decode(&newVal); err != nil {
		return nil, nil, nil, err
	}
	parts := strings.Split(dotPath, ".")
	if sp, locErr := locatePathSpan(body, parts); locErr == nil {
		var existing any
		decOld := json.NewDecoder(bytes.NewReader(body[sp.Start:sp.End]))
		decOld.UseNumber()
		if decOld.Decode(&existing) == nil && existing != nil && newVal != nil {
			if jsonKind(existing) != jsonKind(newVal) {
				return nil, nil, nil, fmt.Errorf("type mismatch at %q: existing value is %s, refusing to overwrite with %s", dotPath, jsonKind(existing), jsonKind(newVal))
			}
		}
	}
	return EditJSONPath(body, dotPath, valueJSON, createMissing)
}

func jsonKind(v any) string {
	switch v.(type) {
	case json.Number, float64, int64, int:
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "null"
	}
}

// EditJSONPath surgically splices replacement JSON into body at dotPath while preserving
// all surrounding key order, float formatting, and whitespace byte-for-byte.
func EditJSONPath(body []byte, dotPath, valueJSON string, createMissing bool) (updated []byte, oldVal any, newVal any, err error) {
	if dotPath == "" {
		return nil, nil, nil, fmt.Errorf("dot path cannot be empty")
	}
	var trimmedVal bytes.Buffer
	if err := json.Compact(&trimmedVal, []byte(valueJSON)); err != nil {
		return nil, nil, nil, fmt.Errorf("invalid replacement JSON %q: %w", valueJSON, err)
	}
	decNew := json.NewDecoder(bytes.NewReader(trimmedVal.Bytes()))
	decNew.UseNumber()
	if err := decNew.Decode(&newVal); err != nil {
		return nil, nil, nil, err
	}

	parts := strings.Split(dotPath, ".")
	sp, err := locatePathSpan(body, parts)
	if err == nil {
		decOld := json.NewDecoder(bytes.NewReader(body[sp.Start:sp.End]))
		decOld.UseNumber()
		_ = decOld.Decode(&oldVal)
		out := make([]byte, 0, len(body)-(sp.End-sp.Start)+trimmedVal.Len())
		out = append(out, body[:sp.Start]...)
		out = append(out, trimmedVal.Bytes()...)
		out = append(out, body[sp.End:]...)
		if !json.Valid(out) {
			return nil, nil, nil, fmt.Errorf("internal error: edited JSON failed validation")
		}
		return out, oldVal, newVal, nil
	}
	if !createMissing {
		return nil, nil, nil, err
	}
	// Create missing leaf key inside existing parent object
	parentParts := parts[:len(parts)-1]
	leafKey := parts[len(parts)-1]
	parentSp := Span{Start: 0, End: len(body)}
	if len(parentParts) > 0 {
		parentSp, err = locatePathSpan(body, parentParts)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("parent path not found: %w", err)
		}
	}
	pStart := skipWS(body, parentSp.Start)
	if pStart >= parentSp.End || body[pStart] != '{' {
		return nil, nil, nil, fmt.Errorf("cannot create key %q inside non-object parent", leafKey)
	}
	closeIdx := parentSp.End - 1
	for closeIdx > pStart && isWS(body[closeIdx]) {
		closeIdx--
	}
	if body[closeIdx] != '}' {
		return nil, nil, nil, fmt.Errorf("malformed parent object")
	}
	// Check if object is empty
	prevNonWS := closeIdx - 1
	for prevNonWS > pStart && isWS(body[prevNonWS]) {
		prevNonWS--
	}
	var keyBuf bytes.Buffer
	enc := json.NewEncoder(&keyBuf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(leafKey)
	encodedKey := strings.TrimSuffix(keyBuf.String(), "\n")

	var ins bytes.Buffer
	if body[prevNonWS] != '{' {
		ins.WriteByte(',')
	}
	ins.WriteString(encodedKey)
	ins.WriteByte(':')
	ins.Write(trimmedVal.Bytes())

	out := make([]byte, 0, len(body)+ins.Len())
	out = append(out, body[:prevNonWS+1]...)
	out = append(out, ins.Bytes()...)
	out = append(out, body[prevNonWS+1:]...)
	if !json.Valid(out) {
		return nil, nil, nil, fmt.Errorf("internal error: created JSON failed validation")
	}
	return out, nil, newVal, nil
}

func locatePathSpan(src []byte, parts []string) (Span, error) {
	pos := skipWS(src, 0)
	end, err := scanJSONValueEnd(src, pos)
	if err != nil {
		return Span{}, err
	}
	cur := Span{Start: pos, End: end}
	for depth, seg := range parts {
		s := skipWS(src, cur.Start)
		if s >= cur.End {
			return Span{}, fmt.Errorf("path segment %q (depth %d) out of bounds", seg, depth)
		}
		switch src[s] {
		case '{':
			found, err := findObjectKeySpan(src, s, cur.End, seg)
			if err != nil {
				return Span{}, fmt.Errorf("at %q: %w", strings.Join(parts[:depth+1], "."), err)
			}
			cur = found
		case '[':
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 {
				return Span{}, fmt.Errorf("expected array index at %q, got %q", strings.Join(parts[:depth+1], "."), seg)
			}
			found, err := findArrayElemSpan(src, s, cur.End, idx)
			if err != nil {
				return Span{}, fmt.Errorf("at %q: %w", strings.Join(parts[:depth+1], "."), err)
			}
			cur = found
		default:
			return Span{}, fmt.Errorf("cannot descend into primitive at %q", strings.Join(parts[:depth+1], "."))
		}
	}
	return cur, nil
}

func findObjectKeySpan(src []byte, objStart, objEnd int, wantKey string) (Span, error) {
	i := skipWS(src, objStart+1)
	if i < objEnd && src[i] == '}' {
		return Span{}, fmt.Errorf("key %q not found", wantKey)
	}
	for i < objEnd {
		i = skipWS(src, i)
		if i >= objEnd || src[i] != '"' {
			return Span{}, fmt.Errorf("expected object key at byte %d", i)
		}
		kEnd, err := scanStringEnd(src, i)
		if err != nil {
			return Span{}, err
		}
		var key string
		if err := json.Unmarshal(src[i:kEnd], &key); err != nil {
			return Span{}, err
		}
		i = skipWS(src, kEnd)
		if i >= objEnd || src[i] != ':' {
			return Span{}, fmt.Errorf("expected ':' after key %q", key)
		}
		vStart := skipWS(src, i+1)
		vEnd, err := scanJSONValueEnd(src, vStart)
		if err != nil {
			return Span{}, err
		}
		if key == wantKey {
			return Span{Start: vStart, End: vEnd}, nil
		}
		i = skipWS(src, vEnd)
		if i >= objEnd {
			break
		}
		if src[i] == ',' {
			i++
			continue
		}
		if src[i] == '}' {
			break
		}
		return Span{}, fmt.Errorf("unexpected byte %q in object", src[i])
	}
	return Span{}, fmt.Errorf("key %q not found", wantKey)
}

func findArrayElemSpan(src []byte, arrStart, arrEnd int, wantIdx int) (Span, error) {
	i := skipWS(src, arrStart+1)
	if i < arrEnd && src[i] == ']' {
		return Span{}, fmt.Errorf("array index %d out of range (empty)", wantIdx)
	}
	idx := 0
	for i < arrEnd {
		vStart := skipWS(src, i)
		vEnd, err := scanJSONValueEnd(src, vStart)
		if err != nil {
			return Span{}, err
		}
		if idx == wantIdx {
			return Span{Start: vStart, End: vEnd}, nil
		}
		idx++
		i = skipWS(src, vEnd)
		if i >= arrEnd {
			break
		}
		if src[i] == ',' {
			i++
			continue
		}
		if src[i] == ']' {
			break
		}
		return Span{}, fmt.Errorf("unexpected byte %q in array", src[i])
	}
	return Span{}, fmt.Errorf("array index %d out of range (len=%d)", wantIdx, idx)
}

func scanJSONValueEnd(src []byte, start int) (int, error) {
	i := skipWS(src, start)
	if i >= len(src) {
		return 0, fmt.Errorf("unexpected EOF while scanning JSON value")
	}
	switch src[i] {
	case '"':
		return scanStringEnd(src, i)
	case '{', '[':
		openB := src[i]
		closeB := byte('}')
		if openB == '[' {
			closeB = ']'
		}
		depth := 0
		for i < len(src) {
			switch src[i] {
			case '"':
				end, err := scanStringEnd(src, i)
				if err != nil {
					return 0, err
				}
				i = end
				continue
			case openB:
				depth++
			case closeB:
				depth--
				if depth == 0 {
					return i + 1, nil
				}
			}
			i++
		}
		return 0, fmt.Errorf("unterminated JSON container")
	default:
		for i < len(src) && !isWS(src[i]) && src[i] != ',' && src[i] != '}' && src[i] != ']' {
			i++
		}
		return i, nil
	}
}

func scanStringEnd(src []byte, start int) (int, error) {
	i := start + 1
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if src[i] == '"' {
			return i + 1, nil
		}
		i++
	}
	return 0, fmt.Errorf("unterminated JSON string")
}

func skipWS(src []byte, i int) int {
	for i < len(src) && isWS(src[i]) {
		i++
	}
	return i
}

func isWS(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}
