package app

import (
	"cc-manager/internal/copilotoauth"
	"cc-manager/internal/errs"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var allowedPaymentMethods = map[string]bool{
	"physical_credit_card": true, "virtual_credit_card": true, "paypal": true,
	"apple_pay": true, "google_pay": true, "third_party_payment": true,
}

func validDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}

// validOptionalMetadataFields reports every problem in the supplier-defined
// optional fields, one FieldError per key.
func validOptionalMetadataFields(in map[string]any) []errs.FieldError {
	var f errs.Fields
	if v, ok := in["remark"]; ok && v != nil && v != "" {
		if _, ok := v.(string); !ok {
			f.Invalid("remark", "备注必须是文本")
		}
	}
	if v, ok := in["payment_method"]; ok && v != nil && v != "" && !allowedPaymentMethods[fmt.Sprint(v)] {
		f.Add("payment_method", errs.FieldUnsupportedValue, "支付方式不在允许范围内")
	}
	if v, ok := in["register_device"]; ok && v != nil && v != "" && v != "Mac" && v != "Windows" && v != "Linux" {
		f.Add("register_device", errs.FieldUnsupportedValue, "注册设备只能是 Mac、Windows 或 Linux")
	}
	if v, ok := in["recharge_time"]; ok && v != nil && v != "" && !validDate(fmt.Sprint(v)) {
		f.Invalid("recharge_time", "充值时间必须是 YYYY-MM-DD 格式的日期")
	}
	if v, ok := in["balance"]; ok && v != nil && v != "" {
		n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil || n < 0 || n > 100 || n != n {
			f.Add("balance", errs.FieldOutOfRange, "余额百分比必须在 0 到 100 之间")
		}
	}
	if v, ok := in["warranty_period"]; ok && v != nil && v != "" {
		n, err := strconv.Atoi(fmt.Sprint(v))
		if err != nil || (n != 1 && n != 7 && n != 30) {
			f.Add("warranty_period", errs.FieldUnsupportedValue, "质保期只能是 1、7 或 30 天")
		}
	}
	if v, ok := in["tags"]; ok && v != nil {
		tags, ok := v.([]any)
		if !ok {
			f.Invalid("tags", "标签必须是文本列表")
		} else {
			seen := map[string]bool{}
			normalized := make([]any, 0, len(tags))
			for _, item := range tags {
				tag, ok := item.(string)
				canonical, known := canonicalizeAccountTag(tag)
				if !ok || !known || seen[canonical] {
					f.Add("tags", errs.FieldUnsupportedValue, "标签只能是“速刷coding”或“coding”，且不能重复")
					break
				}
				seen[canonical] = true
				normalized = append(normalized, canonical)
			}
			if seen["速刷coding"] && seen["coding"] {
				f.Add("tags", errs.FieldMismatch, "速刷coding与coding不能同时使用")
			}
			// Rewrite aliases (速刷/慢蒸) so stored metadata uses the current names.
			if len(normalized) == len(tags) {
				in["tags"] = normalized
			}
		}
	}
	return f.Items()
}

// Local UI uses “速刷coding” / “coding”; the supplier OpenAPI still expects
// “速刷” / “慢蒸”. Map both ways so forms and display stay on the new names
// while upstream payloads keep the old ones.
var accountTagAliases = map[string]string{
	"速刷coding": "速刷coding",
	"coding":   "coding",
	"速刷":       "速刷coding",
	"慢蒸":       "coding",
}

var upstreamTagNames = map[string]string{
	"速刷coding": "速刷",
	"coding":   "慢蒸",
	"速刷":       "速刷",
	"慢蒸":       "慢蒸",
}

func canonicalizeAccountTag(tag string) (string, bool) {
	canonical, ok := accountTagAliases[tag]
	return canonical, ok
}

func normalizeAccountTags(tags []string) []string {
	if len(tags) == 0 {
		return tags
	}
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		canonical, ok := canonicalizeAccountTag(tag)
		if !ok {
			canonical = tag
		}
		if canonical == "" || seen[canonical] {
			continue
		}
		seen[canonical] = true
		out = append(out, canonical)
	}
	return out
}

func upstreamAccountTags(tags []string) []string {
	if len(tags) == 0 {
		return tags
	}
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		upstream, ok := upstreamTagNames[tag]
		if !ok {
			upstream = tag
		}
		if upstream == "" || seen[upstream] {
			continue
		}
		seen[upstream] = true
		out = append(out, upstream)
	}
	return out
}

// tagsForUpstream converts local/display tag values into the names OpenAPI expects.
func tagsForUpstream(raw any) any {
	switch tags := raw.(type) {
	case []string:
		return upstreamAccountTags(tags)
	case []any:
		asStrings := make([]string, 0, len(tags))
		for _, item := range tags {
			if s, ok := item.(string); ok {
				asStrings = append(asStrings, s)
			}
		}
		return upstreamAccountTags(asStrings)
	default:
		return raw
	}
}

// validOptionalMetadata keeps the single-error form for callers that only
// need a yes/no answer.
func validOptionalMetadata(in map[string]any) error {
	if problems := validOptionalMetadataFields(in); len(problems) > 0 {
		return fmt.Errorf("%s", problems[0].Message)
	}
	return nil
}

// validateAuthFields reports every problem in a Claude credential object.
// Field paths are prefixed with auth_json so they match the request body.
// Rejecting an expired local copy does not prove the platform still holds the
// same token; a not-yet-expired but platform-replaced credential can still be
// pushed by "sync saved credentials".
func validateAuthFields(auth map[string]any) []errs.FieldError {
	return validateAuthFieldsAt(auth, time.Now().UTC())
}

// validateAgyAuthFields checks the AGY auth_json shape:
//  1. RT shorthand: {"refresh_token": "..."}
//  2. Full Antigravity CLI / OAuth JSON: {"auth_method": "consumer", "id_token_email": "...", "token": {...}}
func validateAgyAuthFields(auth map[string]any) []errs.FieldError {
	return validateAgyAuthFieldsAt(auth, time.Now().UTC())
}

func isAgyRTAuth(auth map[string]any) bool {
	if auth == nil {
		return false
	}
	if _, hasToken := auth["token"]; hasToken {
		return false
	}
	if method, _ := auth["auth_method"].(string); strings.TrimSpace(method) != "" {
		return false
	}
	_, hasRT := auth["refresh_token"]
	return hasRT
}

func validateAgyAuthFieldsAt(auth map[string]any, _ time.Time) []errs.FieldError {
	var f errs.Fields
	if auth == nil {
		f.Required("auth_json")
		return f.Items()
	}
	// RT shorthand: {"refresh_token":"..."}
	if isAgyRTAuth(auth) {
		rt, _ := auth["refresh_token"].(string)
		if strings.TrimSpace(rt) == "" {
			f.Required("auth_json.refresh_token")
		}
		if email, _ := auth["id_token_email"].(string); strings.TrimSpace(email) != "" {
			if _, err := mail.ParseAddress(strings.TrimSpace(email)); err != nil {
				f.Invalid("auth_json.id_token_email", "凭证邮箱格式不正确")
			}
		}
		return f.Items()
	}
	// Full Antigravity CLI / OAuth JSON
	if method, _ := auth["auth_method"].(string); strings.TrimSpace(method) == "" {
		f.Required("auth_json.auth_method")
	}
	email, _ := auth["id_token_email"].(string)
	email = strings.TrimSpace(email)
	if email == "" {
		f.Required("auth_json.id_token_email")
	} else if _, err := mail.ParseAddress(email); err != nil {
		f.Invalid("auth_json.id_token_email", "凭证邮箱格式不正确")
	}
	token, _ := auth["token"].(map[string]any)
	if token == nil {
		f.Required("auth_json.token")
		return f.Items()
	}
	for _, key := range []string{"access_token", "refresh_token", "expiry"} {
		value, _ := token[key].(string)
		if strings.TrimSpace(value) == "" {
			f.Required("auth_json.token." + key)
		}
	}
	if expiry, ok := token["expiry"].(string); ok && strings.TrimSpace(expiry) != "" {
		if _, err := time.Parse(time.RFC3339Nano, expiry); err != nil {
			if _, err2 := time.Parse(time.RFC3339, expiry); err2 != nil {
				f.Invalid("auth_json.token.expiry", "令牌到期时间必须是 RFC3339 格式")
			}
		}
	}
	return f.Items()
}

func vendorOf(in map[string]any) string {
	return oauthProviderKey(str(in, "vendor"))
}

func validGitHubUsername(account string) bool {
	return copilotoauth.ValidGitHubUsername(account)
}

func isCopilotPlan(plan string) bool {
	switch strings.TrimSpace(plan) {
	case "copilot/business", "copilot/enterprise", "copilot/individual_max", "copilot/pro":
		return true
	default:
		return strings.HasPrefix(strings.TrimSpace(plan), "copilot/")
	}
}

// validateCopilotAuthFields checks the 4-field GitHub Copilot auth_json shape
// required by the upstream supplier. proxy_url never belongs inside auth_json.
func validateCopilotAuthFields(auth map[string]any) []errs.FieldError {
	var f errs.Fields
	if auth == nil {
		f.Required("auth_json")
		return f.Items()
	}
	typ, _ := auth["type"].(string)
	typ = strings.TrimSpace(typ)
	if typ == "" {
		f.Required("auth_json.type")
	} else if typ != "github_oauth" {
		f.Add("auth_json.type", errs.FieldUnsupportedValue, "Copilot 凭证 type 必须为 github_oauth")
	}
	if token, _ := auth["oauth_token"].(string); strings.TrimSpace(token) == "" {
		f.Add("auth_json.oauth_token", errs.FieldRequired, "缺少 Copilot 凭证 oauth_token")
	}
	login, _ := auth["expected_login"].(string)
	login = strings.TrimSpace(login)
	if login == "" {
		f.Add("auth_json.expected_login", errs.FieldRequired, "缺少 Copilot 凭证 expected_login")
	} else if !validGitHubUsername(login) {
		f.Invalid("auth_json.expected_login", "expected_login 须为有效的 GitHub 用户名（不填邮箱或昵称）")
	}
	plan, _ := auth["expected_plan"].(string)
	plan = strings.TrimSpace(plan)
	if plan == "" {
		f.Add("auth_json.expected_plan", errs.FieldRequired, "缺少 Copilot 凭证 expected_plan")
	} else if strings.EqualFold(plan, "free") {
		f.Add("auth_json.expected_plan", errs.FieldUnsupportedValue, "expected_plan 为 free，请核对登录账号或等待订阅/席位生效后重新授权，不要手改套餐值")
	}
	return f.Items()
}

func isAgyPlan(plan string) bool {
	switch strings.TrimSpace(plan) {
	case "agy/pro", "agy/ultra-20x", "agy/ultra-5x":
		return true
	default:
		return strings.HasPrefix(strings.TrimSpace(plan), "agy/")
	}
}

func validateAuthFieldsAt(auth map[string]any, now time.Time) []errs.FieldError {
	var f errs.Fields
	for _, field := range requiredAuth {
		value, ok := auth[field].(string)
		if !ok || strings.TrimSpace(value) == "" {
			f.Required("auth_json." + field)
		}
	}
	if _, ok := auth["id_token"].(string); !ok {
		f.Add("auth_json.id_token", errs.FieldRequired, "缺少身份令牌字段（允许为空）")
	}
	if _, valid := credentialDeviceIDs(auth["claude_device_ids"]); !valid {
		f.Invalid("auth_json.claude_device_ids", "设备标识必须是非空文本")
	}
	for _, key := range []string{"last_refresh", "expired"} {
		if value, ok := auth[key].(string); ok && value != "" {
			at, err := time.Parse(time.RFC3339, value)
			if err != nil {
				f.Invalid("auth_json."+key, errs.Label("auth_json."+key)+"必须是 RFC3339 格式的时间")
				continue
			}
			if key == "expired" && !at.After(now) {
				f.Invalid("auth_json.expired", "访问令牌已过期，请重新授权")
			}
		}
	}
	if value, ok := auth["email"].(string); ok && value != "" {
		if _, err := mail.ParseAddress(value); err != nil {
			f.Invalid("auth_json.email", "凭证邮箱格式不正确")
		}
	}
	if value, ok := auth["proxy_url"].(string); ok && value != "" {
		u, err := url.Parse(value)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
			f.Add("auth_json.proxy_url", errs.FieldUnsupportedValue, "代理地址必须以 http://、https://、socks5:// 或 socks5h:// 开头")
		}
	}
	return f.Items()
}

// validateAuth keeps the legacy code list for callers not yet converted.
func validateAuth(auth map[string]any) []string {
	out := []string{}
	for _, p := range validateAuthFields(auth) {
		suffix := "_INVALID"
		if p.Code == errs.FieldRequired {
			suffix = "_REQUIRED"
		}
		out = append(out, "AUTH_"+strings.ToUpper(strings.TrimPrefix(p.Field, "auth_json."))+suffix)
	}
	return out
}

// Shared vocabularies. Every handler that accepts an account must agree on
// these; keeping them in one place removes the four copies that drifted apart.
// Plan values come from the console GET /api/models model_name list (may
// include spaces or hyphens, e.g. "claude/cc-team-premium"); any non-empty
// trimmed string is accepted locally and the upstream rejects unauthorized SKUs.
var allowedProxySchemes = map[string]bool{"http": true, "https": true, "socks5": true, "socks5h": true}

// optionalMetadataKeys are the supplier-defined optional fields stored in
// accounts.metadata_json and forwarded verbatim on submission.
var optionalMetadataKeys = []string{"balance", "tags", "remark", "payment_method", "register_device", "recharge_time", "warranty_period"}

// supportedRegisterLocations is the platform-accepted registration region set.
// US may omit a custom proxy (platform auto-assigns a US proxy); every other
// region requires the operator to supply one.
var supportedRegisterLocations = map[string]struct{}{
	"US": {}, "VN": {}, "SG": {}, "GB": {}, "MY": {}, "DE": {}, "ID": {}, "HK": {},
	"ZA": {}, "PH": {}, "CA": {}, "KR": {}, "FR": {}, "JP": {}, "TW": {}, "PT": {},
	"AU": {}, "IT": {}, "NL": {}, "BR": {}, "NZ": {}, "PK": {}, "IN": {}, "ES": {},
	"DK": {}, "NP": {}, "IL": {}, "EG": {}, "FI": {}, "AE": {}, "PE": {}, "KH": {},
	"KE": {}, "GE": {}, "TH": {}, "MX": {}, "LT": {}, "IE": {}, "NG": {}, "AF": {},
	"AM": {}, "AZ": {}, "BH": {}, "BD": {}, "BT": {}, "BN": {}, "IQ": {}, "IR": {},
	"JO": {}, "KZ": {}, "KW": {}, "KG": {}, "LA": {}, "LB": {}, "MV": {}, "MN": {},
	"MM": {}, "KP": {}, "OM": {}, "PS": {}, "QA": {}, "SA": {}, "LK": {}, "SY": {},
	"TJ": {}, "TL": {}, "TM": {}, "UZ": {}, "YE": {}, "AL": {}, "AD": {}, "AT": {},
	"BY": {}, "BE": {}, "BA": {}, "BG": {}, "HR": {}, "CY": {}, "CZ": {}, "EE": {},
	"GR": {}, "HU": {}, "IS": {}, "LV": {}, "LI": {}, "LU": {}, "MT": {}, "MD": {},
	"MC": {}, "ME": {}, "MK": {}, "NO": {}, "PL": {}, "RO": {}, "RU": {}, "SM": {},
	"RS": {}, "SK": {}, "SI": {}, "SE": {}, "CH": {}, "UA": {}, "VA": {}, "AG": {},
	"BS": {}, "BB": {}, "BZ": {}, "CR": {}, "CU": {}, "DM": {}, "DO": {}, "SV": {},
	"GD": {}, "GT": {}, "HT": {}, "HN": {}, "JM": {}, "NI": {}, "PA": {}, "KN": {},
	"LC": {}, "VC": {}, "TT": {}, "AR": {}, "BO": {}, "CL": {}, "CO": {}, "EC": {},
	"GY": {}, "PY": {}, "SR": {}, "UY": {}, "VE": {}, "DZ": {}, "AO": {}, "BJ": {},
	"BW": {}, "BF": {}, "BI": {}, "CV": {}, "CM": {}, "CF": {}, "TD": {}, "KM": {},
	"CG": {}, "CD": {}, "CI": {}, "DJ": {}, "GQ": {}, "ER": {}, "SZ": {}, "ET": {},
	"GA": {}, "GM": {}, "GH": {}, "GN": {}, "GW": {}, "LS": {}, "LR": {}, "LY": {},
	"MG": {}, "MW": {}, "ML": {}, "MR": {}, "MU": {}, "MA": {}, "MZ": {}, "NA": {},
	"NE": {}, "RW": {}, "ST": {}, "SN": {}, "SC": {}, "SL": {}, "SO": {}, "SS": {},
	"SD": {}, "TZ": {}, "TG": {}, "TN": {}, "UG": {}, "ZM": {}, "ZW": {}, "FJ": {},
	"KI": {}, "MH": {}, "FM": {}, "NR": {}, "PW": {}, "PG": {}, "WS": {}, "SB": {},
	"TO": {}, "TV": {}, "VU": {}, "TR": {},
}

func validRegisterLocation(loc string) bool {
	_, ok := supportedRegisterLocations[loc]
	return ok
}

// registerLocationNeedsCustomProxy reports whether a region must bring its own
// proxy. Only US can rely on the platform's automatic US proxy assignment.
func registerLocationNeedsCustomProxy(loc string) bool {
	return loc != "" && loc != "US"
}

func authProxyURL(auth map[string]any) string {
	if auth == nil {
		return ""
	}
	s, _ := auth["proxy_url"].(string)
	return strings.TrimSpace(s)
}

func validPlan(plan string) bool { return strings.TrimSpace(plan) != "" }

func validProxyScheme(scheme string) bool { return allowedProxySchemes[strings.ToLower(scheme)] }

// accountIdentityField reports the account problem as a FieldError, or nil.
func accountIdentityField(account string) *errs.FieldError {
	if account == "" {
		return &errs.FieldError{Field: "account", Code: errs.FieldRequired, Message: "缺少账号"}
	}
	if strings.ContainsAny(account, " \t\r\n") {
		return &errs.FieldError{Field: "account", Code: errs.FieldInvalidFormat, Message: "账号不能包含空格"}
	}
	if strings.Contains(account, "@") {
		if _, err := mail.ParseAddress(account); err != nil {
			return &errs.FieldError{Field: "account", Code: errs.FieldInvalidFormat, Message: "账号邮箱格式不正确"}
		}
	}
	return nil
}

// validAccountIdentity accepts a login id or an e-mail address. Whitespace is
// never allowed; anything containing @ must parse as an address.
func validAccountIdentity(account string) error {
	if account == "" {
		return fmt.Errorf("账号不能为空")
	}
	if strings.ContainsAny(account, " \t\r\n") {
		return fmt.Errorf("账号不能包含空格")
	}
	if strings.Contains(account, "@") {
		if _, err := mail.ParseAddress(account); err != nil {
			return fmt.Errorf("账号邮箱格式不正确")
		}
	}
	return nil
}

// pickMetadata copies the optional supplier fields out of a request body,
// dropping empty values so they are not sent as "" upstream.
func pickMetadata(in map[string]any) map[string]any {
	metadata := map[string]any{}
	for _, key := range optionalMetadataKeys {
		if value, ok := in[key]; ok && value != nil && value != "" {
			metadata[key] = value
		}
	}
	if raw, ok := metadata["tags"]; ok {
		switch tags := raw.(type) {
		case []string:
			metadata["tags"] = normalizeAccountTags(tags)
		case []any:
			var asStrings []string
			for _, item := range tags {
				if s, ok := item.(string); ok {
					asStrings = append(asStrings, s)
				}
			}
			metadata["tags"] = normalizeAccountTags(asStrings)
		}
	}
	return metadata
}

// accountDateFields reports format and ordering problems of the three account
// dates, one per field. Empty values are allowed when required is false.
func accountDateFields(registered, start, end string, required bool) []errs.FieldError {
	var f errs.Fields
	valid := map[string]bool{}
	for _, item := range []struct{ key, value string }{{"register_time", registered}, {"plan_start_time", start}, {"plan_end_time", end}} {
		if item.value == "" {
			if required {
				f.Required(item.key)
			}
			continue
		}
		if !validDate(item.value) {
			f.Invalid(item.key, errs.Label(item.key)+"必须是 YYYY-MM-DD 格式的日期")
			continue
		}
		valid[item.key] = true
	}
	if valid["register_time"] && valid["plan_start_time"] && registered > start {
		f.Add("register_time", errs.FieldOutOfRange, "注册日期不能晚于套餐开始日期")
	}
	if valid["plan_start_time"] && valid["plan_end_time"] && start >= end {
		f.Add("plan_end_time", errs.FieldOutOfRange, "套餐结束日期须至少晚于开始日期一天")
	}
	return f.Items()
}

// validateAccountFields checks the profile part of an account body: identity,
// plan, location, dates and optional metadata. It never stops at the first
// problem so the user can fix everything in one round.
func validateAccountFields(in map[string]any, requireDates bool) []errs.FieldError {
	var f errs.Fields
	if p := accountIdentityField(str(in, "account")); p != nil {
		f.Add(p.Field, p.Code, p.Message)
	}
	if plan := str(in, "plan"); !validPlan(plan) {
		f.Required("plan")
	}
	if loc := str(in, "register_location"); (requireDates || loc != "") && !validRegisterLocation(loc) {
		f.Add("register_location", errs.FieldUnsupportedValue, "注册地区不在可选范围内")
	}
	for _, p := range accountDateFields(str(in, "register_time"), str(in, "plan_start_time"), str(in, "plan_end_time"), requireDates) {
		f.Add(p.Field, p.Code, p.Message)
	}
	for _, p := range validOptionalMetadataFields(in) {
		f.Add(p.Field, p.Code, p.Message)
	}
	return f.Items()
}

// validAccountDates checks format and ordering of the three account dates.
// Empty values are allowed when required is false (draft accounts).
func validAccountDates(registered, start, end string, required bool) error {
	for _, item := range []struct{ key, value string }{{"register_time", registered}, {"plan_start_time", start}, {"plan_end_time", end}} {
		if item.value == "" {
			if required {
				return fmt.Errorf("%s 必须为 YYYY-MM-DD", item.key)
			}
			continue
		}
		if !validDate(item.value) {
			return fmt.Errorf("%s 必须为 YYYY-MM-DD", item.key)
		}
	}
	if (registered != "" && start != "" && registered > start) || (start != "" && end != "" && start >= end) {
		return fmt.Errorf("账号日期顺序不正确")
	}
	return nil
}

// normalizeProxyHost trims brackets/spaces and lowercases so host+port
// uniqueness does not depend on how the operator typed the address.
func normalizeProxyHost(host string) string {
	return strings.ToLower(strings.TrimSpace(strings.Trim(host, "[]")))
}

// proxyFieldErrors checks a proxy's scheme, host and port together.
func proxyFieldErrors(scheme, host string, port int) *errs.Error {
	var f errs.Fields
	if scheme == "" {
		f.Required("scheme")
	} else if !validProxyScheme(scheme) {
		f.Add("scheme", errs.FieldUnsupportedValue, "代理协议只能是 http、https、socks5 或 socks5h")
	}
	if host == "" {
		f.Required("host")
	}
	if port < 1 || port > 65535 {
		f.Add("port", errs.FieldOutOfRange, "端口必须在 1 到 65535 之间")
	}
	if f.Len() == 0 {
		if _, err := proxyEndpoint((&url.URL{Scheme: scheme, Host: net.JoinHostPort(normalizeProxyHost(host), strconv.Itoa(port))}).String()); err != nil {
			f.Invalid("host", err.Error())
		}
	}
	return f.Err()
}
