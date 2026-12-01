package output

import (
	"bytes"
	"encoding/json"
	"net"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	privateAddressPattern   = regexp.MustCompile(`(?:\b(?:10(?:\.\d{1,3}){3}|172\.(?:1[6-9]|2\d|3[01])(?:\.\d{1,3}){2}|192\.168(?:\.\d{1,3}){2}|127(?:\.\d{1,3}){3}|169\.254(?:\.\d{1,3}){2})\b|(?:[0-9a-fA-F]{0,4}:){2,}[0-9a-fA-F]{0,4})`)
	internalHostnamePattern = regexp.MustCompile(`(?i)\b(?:localhost|[a-z0-9-]+\.(?:internal|lan|local))\b`)
	embeddedURLPattern      = regexp.MustCompile(`https?://[^\s"'<>]+`)
	filesystemPathPattern   = regexp.MustCompile(`(?i)(^|[\s"'=(])/(?:root|home|users|etc|var|tmp|usr|opt|data|srv|run|mnt|app|workspace|proc|sys|dev)/[^\s"'<>]*`)
	windowsPathPattern      = regexp.MustCompile(`(?i)\b[A-Z]:\\(?:[^\\\s]+\\)*[^\\\s]*`)
	sensitiveQueryNames     = map[string]struct{}{
		"token": {}, "session": {}, "code": {}, "key": {}, "password": {}, "secret": {},
		"auth": {}, "pwd": {}, "api_key": {}, "apikey": {}, "access_token": {}, "refresh_token": {},
	}
	responseMapAllowLists = map[string]map[string]struct{}{
		"api_error_details": allowMapFields("field", "rule", "input", "max_length", "review", "review_token", "form_token", "captcha", "count", "window_seconds", "threshold", "reset_seconds", "retry_after_seconds"),
		"_debug":            allowMapFields("check", "reason", "error_code", "http_status", "origin", "resolved_tier", "credential_mismatch", "field", "rule", "input", "count", "window_seconds", "threshold", "reset_seconds", "rate_limit_class", "rate_limit_count", "rate_limit_window_seconds", "rate_limit_threshold", "rate_limit_reset_seconds", "directive", "blocked_uri", "source_file", "line", "sample", "fix_hint", "computed_allow_list", "resolution_tier", "origin_allowed", "credentials_allowed", "credentials_mismatch", "credentials_mismatch_reason"),
		"review":            allowMapFields("type", "email", "subject"),
		"required_when":     allowMapFields("field", "equals", "in"),
		"max_length_when":   allowMapFields("prefix", "max_length"),
	}
	timeType       = reflect.TypeOf(time.Time{})
	rawMessageType = reflect.TypeOf(json.RawMessage{})
	fieldMapType   = reflect.TypeOf(FieldMap{})
)

// FieldMap serializes only explicitly declared fields from a dynamic object.
type FieldMap struct {
	values  map[string]any
	allowed map[string]struct{}
}

// AllowFields constructs a dynamic JSON object restricted to the named fields.
func AllowFields(values map[string]any, allowed ...string) FieldMap {
	fieldSet := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		fieldSet[field] = struct{}{}
	}
	return FieldMap{values: values, allowed: fieldSet}
}

func (fields FieldMap) MarshalJSON() ([]byte, error) {
	result := make(map[string]any, len(fields.allowed))
	for field := range fields.allowed {
		if value, exists := fields.values[field]; exists {
			result[field] = value
		}
	}
	return json.Marshal(result)
}

// SanitizeJSON returns a JSON-safe copy containing only tagged response fields.
func SanitizeJSON(value any, production bool) any {
	cleaned := sanitizeValue(reflect.ValueOf(value), true, production, "")
	if !cleaned.IsValid() {
		return nil
	}
	return cleaned.Interface()
}

// SanitizeTemplateData returns an escaped-template input copy with risky values scrubbed.
func SanitizeTemplateData(value any, production bool) any {
	cleaned := sanitizeValue(reflect.ValueOf(value), false, production, "")
	if !cleaned.IsValid() {
		return nil
	}
	return cleaned.Interface()
}

// SanitizeString applies the shared response string rules using a field context.
func SanitizeString(value, fieldName string) string {
	return sanitizeString(value, fieldName)
}

func sanitizeValue(value reflect.Value, taggedOnly, production bool, fieldName string) reflect.Value {
	if !value.IsValid() {
		return value
	}
	if value.Type() == fieldMapType && value.CanInterface() {
		fields := value.Interface().(FieldMap)
		values := make(map[string]any, len(fields.allowed))
		for field := range fields.allowed {
			if item, exists := fields.values[field]; exists {
				cleaned := sanitizeValue(reflect.ValueOf(item), taggedOnly, production, field)
				if cleaned.IsValid() && cleaned.CanInterface() {
					values[field] = cleaned.Interface()
				}
			}
		}
		return reflect.ValueOf(FieldMap{values: values, allowed: fields.allowed})
	}
	if value.Kind() == reflect.Interface {
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		inner := sanitizeValue(value.Elem(), taggedOnly, production, fieldName)
		result := reflect.New(value.Type()).Elem()
		if inner.IsValid() && inner.Type().AssignableTo(value.Type()) {
			result.Set(inner)
		} else if inner.IsValid() && inner.Type().Implements(value.Type()) {
			result.Set(inner)
		} else if inner.IsValid() {
			result.Set(inner)
		}
		return result
	}
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		cleaned := sanitizeValue(value.Elem(), taggedOnly, production, fieldName)
		result := reflect.New(value.Type().Elem())
		if cleaned.IsValid() && cleaned.Type().AssignableTo(result.Elem().Type()) {
			result.Elem().Set(cleaned)
		}
		return result
	case reflect.String:
		return reflect.ValueOf(sanitizeString(value.String(), fieldName)).Convert(value.Type())
	case reflect.Struct:
		if value.Type() == timeType {
			return value
		}
		marshalerType := reflect.TypeOf((*json.Marshaler)(nil)).Elem()
		customMarshaler := value.Type().Implements(marshalerType) || reflect.PointerTo(value.Type()).Implements(marshalerType)
		result := reflect.New(value.Type()).Elem()
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			if !result.Field(index).CanSet() || field.PkgPath != "" {
				continue
			}
			if _, private := field.Tag.Lookup("private"); private {
				continue
			}
			if _, internal := field.Tag.Lookup("internal"); internal {
				continue
			}
			if _, sensitive := field.Tag.Lookup("sensitive"); sensitive {
				continue
			}
			tag, tagged := field.Tag.Lookup("json")
			if tag == "-" && !customMarshaler {
				continue
			}
			name := strings.Split(tag, ",")[0]
			if name == "" {
				if taggedOnly && !tagged {
					continue
				}
				name = field.Name
			}
			if name == "details" && (strings.Contains(value.Type().Name(), "APIResponse") || strings.Contains(value.Type().Name(), "routeAPIResponse")) {
				name = "api_error_details"
			}
			if production && field.Tag.Get("dev_only") == "true" {
				continue
			}
			if field.Name == "Data" && value.Kind() == reflect.Struct {
				answerSource := ""
				switch value.Type().Name() {
				case "DirectAnswerResponse":
					answerSource = "direct"
				case "InstantAnswerResponse":
					answerSource = "instant"
				}
				if answerSource != "" {
					answerTypeField := value.FieldByName("Type")
					if answerTypeField.IsValid() && answerTypeField.Kind() == reflect.String {
						cleaned := sanitizeAnswerMap(answerSource, answerTypeField.String(), value.Field(index), production)
						if cleaned.IsValid() && cleaned.Type().AssignableTo(result.Field(index).Type()) {
							result.Field(index).Set(cleaned)
						}
						continue
					}
				}
			}
			cleaned := sanitizeValue(value.Field(index), taggedOnly, production, name)
			if cleaned.IsValid() && cleaned.Type().AssignableTo(result.Field(index).Type()) {
				result.Field(index).Set(cleaned)
			}
		}
		return result
	case reflect.Map:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		result := reflect.MakeMapWithSize(value.Type(), value.Len())
		rootEnvelopeFields := map[string]struct{}(nil)
		if fieldName == "" && value.Type().Key().Kind() == reflect.String {
			keyType := value.Type().Key()
			if value.MapIndex(reflect.ValueOf("ok").Convert(keyType)).IsValid() {
				rootEnvelopeFields = allowMapFields("ok", "data", "error", "message", "details", "pagination", "meta", "_debug")
			} else if value.MapIndex(reflect.ValueOf("jsonrpc").Convert(keyType)).IsValid() {
				rootEnvelopeFields = allowMapFields("jsonrpc", "id", "result", "error")
			}
		}
		iterator := value.MapRange()
		for iterator.Next() {
			key := iterator.Key()
			if rootEnvelopeFields != nil && key.Kind() == reflect.String {
				if _, ok := rootEnvelopeFields[key.String()]; !ok {
					continue
				}
			}
			if key.Kind() == reflect.String {
				if allowed, constrained := responseMapAllowLists[strings.ToLower(fieldName)]; constrained {
					if _, ok := allowed[key.String()]; !ok {
						continue
					}
				}
			}
			name := fieldName
			if key.Kind() == reflect.String {
				name = key.String()
			}
			cleaned := sanitizeValue(iterator.Value(), taggedOnly, production, name)
			if cleaned.IsValid() && cleaned.Type().AssignableTo(value.Type().Elem()) {
				result.SetMapIndex(key, cleaned)
			}
		}
		return result
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		if value.Type() == rawMessageType && value.CanInterface() {
			cleaned, err := SanitizeJSONBytes(value.Bytes(), production)
			if err != nil {
				return reflect.Zero(value.Type())
			}
			return reflect.ValueOf(json.RawMessage(cleaned))
		}
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return value
		}
		result := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for index := 0; index < value.Len(); index++ {
			cleaned := sanitizeValue(value.Index(index), taggedOnly, production, fieldName)
			if cleaned.IsValid() && cleaned.Type().AssignableTo(result.Index(index).Type()) {
				result.Index(index).Set(cleaned)
			}
		}
		return result
	case reflect.Array:
		result := reflect.New(value.Type()).Elem()
		for index := 0; index < value.Len(); index++ {
			cleaned := sanitizeValue(value.Index(index), taggedOnly, production, fieldName)
			if cleaned.IsValid() && cleaned.Type().AssignableTo(result.Index(index).Type()) {
				result.Index(index).Set(cleaned)
			}
		}
		return result
	default:
		return value
	}
}

func sanitizeAnswerMap(source, answerType string, value reflect.Value, production bool) reflect.Value {
	if value.Kind() != reflect.Map || value.IsNil() {
		return value
	}
	allowed, exists := answerDataFields[source][answerType]
	result := reflect.MakeMapWithSize(value.Type(), value.Len())
	if !exists {
		return result
	}
	iterator := value.MapRange()
	for iterator.Next() {
		key := iterator.Key()
		if key.Kind() != reflect.String {
			continue
		}
		if _, ok := allowed[key.String()]; !ok {
			continue
		}
		cleaned := sanitizeValue(iterator.Value(), true, production, key.String())
		if cleaned.IsValid() && cleaned.Type().AssignableTo(value.Type().Elem()) {
			result.SetMapIndex(key, cleaned)
		}
	}
	return result
}

func allowMapFields(fields ...string) map[string]struct{} {
	allowed := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		allowed[field] = struct{}{}
	}
	return allowed
}

func sanitizeString(value, fieldName string) string {
	name := strings.ToLower(fieldName)
	if isURLField(name) {
		value = redactURLQuery(value)
	} else {
		value = embeddedURLPattern.ReplaceAllStringFunc(value, redactURLQuery)
	}
	value = internalHostnamePattern.ReplaceAllString(value, "[redacted]")
	value = privateAddressPattern.ReplaceAllStringFunc(value, func(candidate string) string {
		if address := net.ParseIP(candidate); address != nil && (address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast()) {
			return "[redacted]"
		}
		return candidate
	})
	value = filesystemPathPattern.ReplaceAllString(value, "$1[redacted]")
	value = windowsPathPattern.ReplaceAllString(value, "[redacted]")
	maximum := 0
	switch {
	case strings.Contains(name, "url") || strings.Contains(name, "uri"):
		maximum = 256
	case strings.Contains(name, "message") || strings.Contains(name, "sample"):
		maximum = 200
	case strings.Contains(name, "stack"):
		maximum = 2048
	}
	if maximum > 0 {
		if strings.Contains(name, "stack") {
			if len(value) > maximum {
				value = value[:maximum]
				for !utf8.ValidString(value) {
					value = value[:len(value)-1]
				}
			}
		} else if utf8.RuneCountInString(value) > maximum {
			end := len(value)
			count := 0
			for index := range value {
				if count == maximum {
					end = index
					break
				}
				count++
			}
			value = value[:end]
		}
	}
	return value
}

func isURLField(name string) bool {
	return name == "url" || name == "uri" || strings.HasSuffix(name, "_url") || strings.HasSuffix(name, "url") || strings.HasSuffix(name, "_uri") || strings.HasSuffix(name, "uri")
}

func redactURLQuery(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "[redacted]"
	}
	if hostname := strings.ToLower(parsed.Hostname()); hostname != "" {
		address := net.ParseIP(hostname)
		if address != nil && (address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast()) ||
			hostname == "localhost" || !strings.Contains(hostname, ".") || strings.HasSuffix(hostname, ".local") || strings.HasSuffix(hostname, ".internal") || strings.HasSuffix(hostname, ".lan") {
			parsed.Host = "redacted.invalid"
		}
	}
	if parsed.RawQuery == "" {
		return parsed.String()
	}
	query := parsed.Query()
	for name := range query {
		if _, sensitive := sensitiveQueryNames[strings.ToLower(name)]; sensitive {
			query.Del(name)
		}
	}
	parsed.RawQuery = query.Encode()
	if len(parsed.RawQuery) > 0 || strings.Contains(raw, "?") {
		return parsed.String()
	}
	return strings.TrimSuffix(parsed.String(), "?")
}

// SanitizeJSONBytes sanitizes JSON while retaining its standard object/array shape.
func SanitizeJSONBytes(raw []byte, production bool) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.MarshalIndent(SanitizeJSON(value, production), "", "  ")
}
