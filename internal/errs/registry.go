package errs

var registry = map[string]Def{}

func register(defs ...Def) {
	for _, d := range defs {
		if _, dup := registry[d.Code]; dup {
			panic("errs: duplicate code " + d.Code)
		}
		registry[d.Code] = d
	}
}

// Registered codes. Phase 1 keeps every code the application already uses;
// phase 2 merges the ones whose Doc says so.
func init() {
	register(
		Def{Code: "AUTH_REQUIRED", Category: CategoryAuth, Status: 401, Action: ActionLogin, Message: "尚未登录或登录已失效", MessageEN: "Not signed in or your session has expired", Hint: "请重新登录", HintEN: "Sign in again", Doc: "无会话、会话被清理或服务重启；USER_DISABLED 情形阶段 2 拆出"},
		Def{Code: "AUTH_INVALID", Category: CategoryAuth, Status: 401, Action: ActionFixInput, Message: "账号或密码不正确", MessageEN: "Incorrect username or password", Doc: "登录失败；不区分用户不存在与密码错误"},
		Def{Code: "AUTH_RATE_LIMITED", Category: CategoryRateLimit, Status: 429, Action: ActionWait, Message: "登录尝试过于频繁", MessageEN: "Too many sign-in attempts", Hint: "请稍后再试", HintEN: "Try again later", Doc: "登录节流"},
		Def{Code: "CAPTCHA_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "验证码错误或已过期", MessageEN: "Incorrect or expired captcha", Hint: "请刷新验证码后重试", HintEN: "Refresh the captcha and try again", Doc: "登录图形验证码缺失、不匹配或已消费"},
		Def{Code: "CSRF_FAILED", Category: CategoryAuth, Status: 403, Action: ActionRetry, Message: "页面会话已过期", MessageEN: "Page session has expired", Hint: "请刷新页面后重试", HintEN: "Refresh the page and try again", Doc: "缺少或不匹配的 X-CSRF-Token"},
		Def{Code: "ORIGIN_FAILED", Category: CategoryAuth, Status: 403, Action: ActionNone, Message: "请求来源与当前站点不一致", MessageEN: "Request origin does not match this site", Doc: "Origin 头与 Host 不匹配"},
		Def{Code: "PERMISSION_DENIED", Category: CategoryPermission, Status: 403, Action: ActionContactAdmin, Message: "当前账号没有执行此操作的权限", MessageEN: "Your account does not have permission for this action", Hint: "如需此权限请联系管理员", HintEN: "Contact an administrator if you need this permission", Doc: "details.permission 为所需权限；阶段 1 保留自定义文案", AllowCustomMessage: true},
		Def{Code: "ONBOARD_DISABLED", Category: CategoryPermission, Status: 403, Action: ActionContactAdmin, Message: "当前账号已被禁止上号", MessageEN: "Onboarding is disabled for your account", Hint: "请联系管理员开启上号权限", HintEN: "Contact an administrator to enable onboarding", Doc: "users.can_onboard=0 时拦截新建/上号/导入/Claude OAuth"},
		Def{Code: "ONBOARD_OUTSIDE_WINDOW", Category: CategoryPermission, Status: 403, Action: ActionWait, Message: "当前不在可上号时间段内", MessageEN: "Outside the allowed onboarding hours", Hint: "请在系统设置的允许时段内再试，或联系管理员", HintEN: "Try again during the allowed window in system settings, or contact an administrator", Doc: "system_settings 上号时间窗；空窗=全天"},
		Def{Code: "ONBOARD_DAILY_LIMIT", Category: CategoryPermission, Status: 403, Action: ActionWait, Message: "今日上号次数已达上限", MessageEN: "Daily onboarding limit reached", Hint: "请明日再试，或联系管理员调整限额", HintEN: "Try again tomorrow or contact an administrator to adjust the limit", Doc: "全局 daily_onboard_max 或用户 daily_onboard_limit；0=不限制；按 Asia/Shanghai 自然日统计 account.submit"},
		Def{Code: "PAYLOAD_TOO_LARGE", Category: CategoryValidation, Status: 413, Action: ActionFixInput, Message: "提交的内容超过大小限制", MessageEN: "Submitted content exceeds the size limit", Hint: "请减少单次提交的数据量", HintEN: "Reduce the amount of data per request", Doc: "请求体超过上限"},
		Def{Code: "METHOD_NOT_ALLOWED", Category: CategoryValidation, Status: 405, Action: ActionNone, Message: "不支持的请求方式", MessageEN: "HTTP method not allowed", Doc: "路由存在但方法不匹配"},
		Def{Code: "QUERY_SCOPE_TOO_LARGE", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "单次最多选择 10000 个账号", MessageEN: "You can select at most 10,000 accounts at once", Hint: "请缩小选择范围", HintEN: "Narrow the selection", Doc: "账单查询范围"},
		Def{Code: "VALIDATION_FAILED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "提交的资料不符合要求", MessageEN: "Submitted data does not meet requirements", Hint: "请修改标出的字段后重新提交", HintEN: "Fix the highlighted fields and submit again", Doc: "字段级问题在 fields 中逐项列出", AllowCustomMessage: true},
		Def{Code: "PASSWORD_REQUIRED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "缺少密码", MessageEN: "Password is required", Doc: "HTTP 层阶段 2 并入 fields；预检保留"},
		Def{Code: "PASSWORD_INVALID", Category: CategoryAuth, Status: 403, Action: ActionFixInput, Message: "当前密码不正确", MessageEN: "Current password is incorrect", Doc: "修改密码时旧密码校验"},
		Def{Code: "ACCOUNT_REQUIRED", Category: CategoryValidation, Status: 400, Action: ActionFixInput, Message: "缺少账号", MessageEN: "Account is required", Doc: "HTTP 层阶段 2 并入 fields；预检保留"},
		Def{Code: "ACCOUNT_WHITESPACE", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "账号不能包含空格", MessageEN: "Account cannot contain spaces", Doc: "导入预览行问题"},
		Def{Code: "ACCOUNT_EMAIL_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "账号邮箱格式不正确", MessageEN: "Account email format is invalid", Doc: "预检 / 导入"},
		Def{Code: "PLAN_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "套餐不在允许范围内", MessageEN: "Plan is not in the allowed set", Doc: "导入预览行问题"},
		Def{Code: "PLAN_REQUIRED", Category: CategoryValidation, Action: ActionFixInput, Message: "缺少有效套餐", MessageEN: "A valid plan is required", Doc: "预检"},
		Def{Code: "AUTH_JSON_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "Claude 凭证格式不正确", MessageEN: "Claude credentials format is invalid", Doc: "导入预览行问题"},
		Def{Code: "CREDENTIALS_INCOMPLETE", Category: CategoryValidation, Action: ActionFixInput, Message: "Claude 凭证字段不完整", MessageEN: "Claude credentials are incomplete", Hint: "请补充或修正标出的凭证字段", HintEN: "Complete or fix the highlighted credential fields", Doc: "预检：每个有问题的凭证字段一条，field 为路径，message 为字段文案"},
		Def{Code: "CREDENTIAL_EXPIRED", Category: CategoryValidation, Action: ActionReauthorize, Message: "访问令牌已过期", MessageEN: "Access credential has expired", Hint: "请重新授权后再提交", HintEN: "Re-authorize before submitting again", Doc: "异步提交：排队或执行时发现凭证已过期；勿用未注册的 AUTH_EXPIRED_INVALID"},
		Def{Code: "CREDENTIALS_REQUIRED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "缺少 Claude 凭证", MessageEN: "Claude credentials are required", Hint: "请先完成授权或粘贴已有凭证", HintEN: "Authorize first or paste existing credentials", Doc: "上号前必须有凭证"},
		Def{Code: "PLATFORM_CONNECTION_REQUIRED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "缺少平台连接", MessageEN: "Platform connection is required", Hint: "请选择要提交的供应商平台", HintEN: "Select the supplier platform to submit to", Doc: "HTTP 层阶段 2 并入 fields；预检保留"},
		Def{Code: "PREFLIGHT_BLOCKED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "资料或凭证未完善", MessageEN: "Profile or credentials are incomplete", Hint: "请按预检提示补充后再提交", HintEN: "Follow the preflight prompts before submitting", Doc: "预检有 error 项时拒绝提交"},
		Def{Code: "PROXY_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "代理配置不可用", MessageEN: "Proxy configuration is not usable", Hint: "请检查代理协议、主机、端口与认证信息", HintEN: "Check protocol, host, port, and authentication", Doc: "代理不存在、已停用或字段无效；HTTP 与任务共用", AllowCustomMessage: true},
		Def{Code: "PROXY_UNREACHABLE", Category: CategoryValidation, Status: 422, Retryable: true, Action: ActionFixInput, Message: "本机检测未通过，代理未保存", MessageEN: "Local probe failed; proxy was not saved", Hint: "请检查代理地址、认证与本机检测路径后重试", HintEN: "Check the proxy address, authentication, and local probe path, then retry", Doc: "新增代理强制本机检测失败；AllowCustomMessage 带探测文案；details.stage 为探测阶段", AllowCustomMessage: true},
		Def{Code: "PROXY_SETTINGS_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "代理网络设置不正确", MessageEN: "Proxy network settings are invalid", Doc: "代理池前置代理设置", AllowCustomMessage: true},
		Def{Code: "OPTIONAL_METADATA_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "补充信息格式不正确", MessageEN: "Optional metadata format is invalid", Doc: "余额、标签、支付方式等选填项"},
		Def{Code: "OAUTH_RESULT_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "授权结果无法识别", MessageEN: "Authorization result could not be recognized", Hint: "请粘贴 Claude 授权页给出的授权码或完整回调地址", HintEN: "Paste the authorization code or full callback URL from the Claude authorization page", Doc: "本地解析错误，文案由解析器给出", AllowCustomMessage: true},
		Def{Code: "OAUTH_PROXY_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "授权使用的代理不可用", MessageEN: "Proxy used for authorization is not usable", Hint: "请更换代理后重新生成授权链接", HintEN: "Choose another proxy and generate a new authorization link", Doc: "—", AllowCustomMessage: true},
		Def{Code: "OAUTH_PROXY_UNREACHABLE", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "所选代理连不上 Claude", MessageEN: "Selected proxy cannot reach Claude", Hint: "请更换代理后重试；代理本身可能已失效", HintEN: "Try another proxy; it may no longer be working", Doc: "出口问题：探测阶段除 429 外的任何失败（连接失败、超时、非 JSON 的 401/403、5xx、200 非 JSON 等，此时尚未提交任何身份）；兑换阶段连接失败，或 token 请求收到非 JSON 体的 401/403（代理/WAF 拦截页，授权码未到达上游，会话保留可重试）。details.oauth_stage 为阶段，upstream_status 为上游状态", AllowCustomMessage: true},
		Def{Code: "CONNECTION_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "平台连接配置无效", MessageEN: "Platform connection configuration is invalid", Hint: "请检查平台地址和令牌", HintEN: "Check the platform URL and credentials", Doc: "—"},
		Def{Code: "CONNECTION_DISABLED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "平台连接已停用或未配置令牌", MessageEN: "Platform connection is disabled or missing credentials", Hint: "请在平台设置中启用并填写令牌", HintEN: "Enable it and set credentials in platform settings", Doc: "—"},
		Def{Code: "ACCOUNT_LINK_MISSING", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "部分账号未关联该平台或已归档", MessageEN: "Some accounts are not linked to this platform or are archived", Hint: "请检查选择范围", HintEN: "Review the selection", Doc: "账单同步范围"},
		Def{Code: "NO_LINKED_ACCOUNTS", Category: CategoryValidation, Status: 422, Action: ActionNone, Message: "所选范围没有可同步的关联账号", MessageEN: "No linked accounts in the selected scope to sync", Doc: "账单同步范围"},
		Def{Code: "NO_RETRY_ITEMS", Category: CategoryValidation, Status: 422, Action: ActionNone, Message: "没有仍在可查窗口内的失败项", MessageEN: "No failed items remain within the query window", Doc: "账单重试"},
		Def{Code: "SYNC_SCOPE_TOO_LARGE", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "同步范围过大", MessageEN: "Sync scope is too large", Hint: "请缩小账号或日期范围", HintEN: "Reduce the account or date range", Doc: "账单同步范围"},
		Def{Code: "UPSTREAM_ID_INVALID", Category: CategoryValidation, Status: 422, Action: ActionCheckPlatform, Message: "账号缺少有效的供应商账号编号", MessageEN: "Account is missing a valid supplier account ID", Hint: "请先在平台核实该账号", HintEN: "Verify the account on the platform first", Doc: "账单同步 / 查询"},
		Def{Code: "BILL_ACCOUNT_AMBIGUOUS", Category: CategoryValidation, Status: 422, Action: ActionCheckPlatform, Message: "同一交付编号关联了多个本地账号", MessageEN: "Multiple local accounts share the same delivery ID", Hint: "请先核实账号关联", HintEN: "Verify account linkage first", Doc: "账单查询"},
		Def{Code: "BILL_ACCOUNT_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "交付编号必须为正整数且不能重复", MessageEN: "Delivery IDs must be positive integers and must not duplicate", Doc: "账单查询"},
		Def{Code: "BILL_ACCOUNT_LIMIT", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "请选择 1 至 100 个已上号账号", MessageEN: "Select between 1 and 100 onboarded accounts", Doc: "账单查询"},
		Def{Code: "BILL_ACCOUNT_UNLINKED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "部分交付编号未关联到所选平台", MessageEN: "Some delivery IDs are not linked to the selected platform", Hint: "请选择该平台已上号的账号", HintEN: "Select accounts already onboarded on this platform", Doc: "账单查询"},
		Def{Code: "BILL_RANGE_EXPIRED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "开始日期不得早于平台业务日期的 90 天前", MessageEN: "Start date cannot be more than 90 days before the platform business date", Doc: "账单查询窗口"},
		Def{Code: "BILL_RANGE_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "账单日期范围不正确", MessageEN: "Billing date range is invalid", Doc: "HTTP 与同步项共用"},
		Def{Code: "BILL_WINDOW_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "账单日期不在可查询窗口内", MessageEN: "Billing dates are outside the query window", Doc: "HTTP 与同步项共用"},
		Def{Code: "NOT_FOUND", Category: CategoryNotFound, Status: 404, Action: ActionNone, Message: "资源不存在或已被删除", MessageEN: "Resource does not exist or was deleted", Doc: "details.resource 指明资源类型", AllowCustomMessage: true},
		Def{Code: "OAUTH_SESSION_EXPIRED", Category: CategoryNotFound, Status: 404, Action: ActionReauthorize, Message: "授权链接已失效", MessageEN: "Authorization link has expired", Hint: "请重新获取授权链接", HintEN: "Generate a new authorization link", Doc: "链接过期、被替换、已取消、已完成提交或不属于当前会话；缓存令牌在会话等待期间过期时同样返回此码并带 details.oauth_session_expired=true"},
		Def{Code: "IMPORT_EXPIRED", Category: CategoryConflict, Status: 409, Action: ActionRetry, Message: "导入预览已过期", MessageEN: "Import preview has expired", Hint: "请重新上传文件生成预览", HintEN: "Upload the file again to create a new preview", Doc: "—"},
		Def{Code: "VERSION_CONFLICT", Category: CategoryConflict, Status: 409, Action: ActionRetry, Message: "资料已被其他操作更新", MessageEN: "Record was updated by another operation", Hint: "请刷新后重新提交", HintEN: "Refresh and submit again", Doc: "乐观锁冲突；HTTP 与任务共用"},
		Def{Code: "ACCOUNT_EXISTS", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "账号已存在", MessageEN: "Account already exists", Hint: "同一账号不能重复创建", HintEN: "The same account cannot be created twice", Doc: "—"},
		Def{Code: "IDEMPOTENCY_CONFLICT", Category: CategoryConflict, Status: 409, Action: ActionRetry, Message: "该重复提交保护键已用于其他内容", MessageEN: "Idempotency key was already used for different content", Hint: "请刷新页面后重新提交", HintEN: "Refresh the page and submit again", Doc: "同 key 不同载荷", AllowCustomMessage: true},
		Def{Code: "ARCHIVED", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "账号已归档", MessageEN: "Account is archived", Hint: "请先恢复账号", HintEN: "Restore the account first", Doc: "—"},
		Def{Code: "ACCOUNT_DELIVERED", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "平台已接收该账号", MessageEN: "Platform has already accepted this account", Hint: "如需下架请改用归档", HintEN: "Use archive instead if you need to remove it", Doc: "删除保护：已上号不可删；结果待确认可删本地", AllowCustomMessage: true},
		Def{Code: "ACCOUNT_IN_PROGRESS", Category: CategoryConflict, Status: 409, Action: ActionWait, Message: "账号正在上号中", MessageEN: "Account onboarding is in progress", Hint: "请等待结果后再操作", HintEN: "Wait for the result before taking further action", Doc: "删除保护", AllowCustomMessage: true},
		Def{Code: "PROXY_IN_USE", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "仍有账号绑定该代理", MessageEN: "Accounts are still bound to this proxy", Hint: "请先在账号中解绑或归档账号", HintEN: "Unbind from accounts or archive them first", Doc: "—", AllowCustomMessage: true},
		Def{Code: "CONNECTION_IN_USE", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "平台连接仍有关联账号、任务或历史账单", MessageEN: "Platform connection still has linked accounts, jobs, or billing history", Hint: "请保留连接并停用", HintEN: "Keep the connection and disable it instead", Doc: "—"},
		Def{Code: "ROLE_IN_USE", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "仍有用户绑定此角色", MessageEN: "Users are still assigned to this role", Hint: "请先解除绑定", HintEN: "Unassign them first", Doc: "—"},
		Def{Code: "ROLE_IMMUTABLE", Category: CategoryConflict, Status: 422, Action: ActionNone, Message: "内置角色不能修改或删除", MessageEN: "Built-in roles cannot be changed or deleted", Doc: "—", AllowCustomMessage: true},
		Def{Code: "LAST_ADMIN", Category: CategoryConflict, Status: 422, Action: ActionNone, Message: "至少保留一个启用的管理员", MessageEN: "At least one enabled administrator must remain", Doc: "—"},
		Def{Code: "SELF_DELETE", Category: CategoryConflict, Status: 422, Action: ActionNone, Message: "不能删除自己", MessageEN: "You cannot delete yourself", Doc: "—"},
		Def{Code: "SELF_DEMOTION", Category: CategoryConflict, Status: 422, Action: ActionNone, Message: "不能移除自己的管理员角色", MessageEN: "You cannot remove your own administrator role", Doc: "—"},
		Def{Code: "SELF_DISABLE", Category: CategoryConflict, Status: 422, Action: ActionNone, Message: "不能停用自己", MessageEN: "You cannot disable yourself", Doc: "—"},
		Def{Code: "RATE_LIMITED", Category: CategoryRateLimit, Status: 429, Action: ActionWait, Message: "操作过于频繁", MessageEN: "Too many requests", Hint: "请稍后再试", HintEN: "Try again later", Doc: "details.retry_after_seconds 与 Retry-After 头一致"},
		Def{Code: "OAUTH_BUSY", Category: CategoryRateLimit, Status: 429, Retryable: true, Action: ActionWait, Message: "授权会话较多", MessageEN: "Many authorization sessions are active", Hint: "请稍后重试", HintEN: "Try again shortly", Doc: "details.oauth_busy_reason 说明原因并决定 retry_after_seconds（与 Retry-After 头一致）：session_in_flight 同一会话正在兑换或提交（2 秒）、owner_lock 同一浏览器会话并发生成链接（5 秒）、queue_timeout / exit_timeout / pacing_timeout 排队 30 秒预算（全局闸门、单出口闸门、出口间隔共用）用尽（约 10 秒并带抖动）、store_full 待授权链接达 512 上限（15 秒）、cancelled 排队期间请求被取消（1 秒）", AllowCustomMessage: true},
		Def{Code: "OAUTH_RATE_LIMITED", Category: CategoryRateLimit, Status: 429, Retryable: true, Action: ActionWait, Message: "Claude 授权暂时限流", MessageEN: "Claude authorization is temporarily rate limited", Hint: "请稍后再试，勿连续重新授权", HintEN: "Wait before re-authorizing repeatedly", Doc: "上游 429（探测、兑换或资料读取）或本地冷却命中；details.retry_after_seconds 与 Retry-After 头一致。冷却键：已有账号按账号 ID，兑换返回邮箱后另按邮箱，新账号在拿到邮箱前按已登录浏览器会话；兑换成功后只对账号 ID/邮箱播种 60 秒冷却，不影响同一操作者的下一个新账号。等待不少于 60 秒且不设业务时长上限；命中时保留链接，profile 限流保留已取得令牌，重试只读取资料；开始接口可 200 返回原链接加 retry_after_seconds，刷新或取消不能清除冷却", AllowCustomMessage: true},
		Def{Code: "OAUTH_EXCHANGE_FAILED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "授权码兑换失败", MessageEN: "Failed to exchange authorization code", Hint: "请确认粘贴的是本次链接返回的授权码", HintEN: "Confirm you pasted the code from this authorization link", Doc: "授权码无效、过期、已使用（400/404/409），或成功响应数据无效；终止会话时 details.oauth_session_expired=true，前端须清除失效链接；details.upstream_status 为上游状态（如有），不含上游响应", AllowCustomMessage: true},
		Def{Code: "OAUTH_SUPPLIER_REJECTED", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "Claude 授权服务暂时故障", MessageEN: "Claude authorization service is temporarily unavailable", Hint: "稍后按原链接重试即可", HintEN: "Retry later using the same link", Doc: "兑换时上游 5xx；已有链接与授权码保留，可直接重试", AllowCustomMessage: true},
		Def{Code: "OAUTH_IDENTITY_REJECTED", Category: CategoryUpstream, Status: 403, Action: ActionReauthorize, Message: "Claude 拒绝了当前身份", MessageEN: "Claude rejected the current identity", Hint: "请检查账号授权状态，稍后重新授权", HintEN: "Check authorization status and authorize again later", Doc: "兑换（token 阶段）返回 JSON 错误体的 401/403：同一授权码重放不会成功，会话终止并带 details.oauth_session_expired=true，需重新生成链接（非 JSON 拦截页归 OAUTH_PROXY_UNREACHABLE）；资料读取（profile/roles 阶段）返回 401/403：令牌与会话保留，可按阶段重试或手动补填。details.upstream_status 为上游状态；不据此推断封号原因"},
		Def{Code: "ENCRYPTION_KEY_REQUIRED", Category: CategoryConfig, Status: 503, Action: ActionContactAdmin, Message: "服务尚未配置凭证加密密钥", MessageEN: "Credential encryption key is not configured", Hint: "请联系管理员完成配置", HintEN: "Contact an administrator to complete setup", Doc: "HTTP 与任务共用", AllowCustomMessage: true},
		Def{Code: "OAUTH_SESSION_CONFLICT", Category: CategoryConflict, Status: 409, Action: ActionFixInput, Message: "授权会话与当前操作不一致", MessageEN: "Authorization session does not match the current action", Doc: "同一浏览器会话已有另一账号或出口的待授权链接（details.oauth_session_id/proxy_id/account_id/stage 指出该链接），需显式 refresh 或 cancel；提交阶段表示 oauth_session_id 与提交的账号、凭证或邮箱不一致", AllowCustomMessage: true},
		Def{Code: "OAUTH_PROXY_CHANGED", Category: CategoryConflict, Status: 409, Action: ActionReauthorize, Message: "授权出口已变化，请显式重新授权", MessageEN: "Authorization egress changed; re-authorize explicitly", Doc: "授权期间代理指纹改变；pending 保留但提交需用原出口或重新开始", AllowCustomMessage: true},
		Def{Code: "PROXY_BINDING_CHANGED", Category: CategoryConflict, Status: 409, Action: ActionReauthorize, Message: "凭证出口与代理绑定不一致，请重新授权", MessageEN: "Credential egress does not match proxy binding; re-authorize", Doc: "已保存凭证 proxy_url 与当前选中代理不一致；需显式重签", AllowCustomMessage: true},
		Def{Code: "CREDENTIAL_STALE", Category: CategoryConflict, Status: 409, Action: ActionReauthorize, Message: "凭证早于已保存版本或新旧关系不明确", MessageEN: "Credentials are older than the saved version or ordering is ambiguous", Doc: "防止旧快照回滚：以 last_refresh 为主序（本次更晚即接受），相同或缺失时比较 expired；两者都相同而令牌不同视为无法排序。details.field/saved/incoming 给出被比较的字段与两侧时间", AllowCustomMessage: true},
		Def{Code: "OAUTH_RETRYABLE", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "授权请求暂时失败，请重试当前阶段", MessageEN: "Authorization request failed temporarily; retry the current stage", Doc: "未分类的瞬时上游失败；网络/协议阶段都能触发；不改变 pending", AllowCustomMessage: true},
		Def{Code: "OAUTH_RESPONSE_INVALID", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "授权响应格式异常，请按当前阶段重试", MessageEN: "Authorization response format is invalid; retry the current stage", Doc: "上游响应不是 JSON 或字段缺失。token 阶段：授权码可能已被消费，会话终止并带 details.oauth_session_expired=true，需重新授权；profile/roles 阶段：令牌与会话保留，可按阶段重试或手动补填", AllowCustomMessage: true},
		Def{Code: "OAUTH_START_FAILED", Category: CategoryInternal, Status: 500, Retryable: true, Action: ActionRetry, Message: "无法生成授权链接", MessageEN: "Could not generate authorization link", Hint: "请稍后重试", HintEN: "Try again later", Doc: "随机数生成失败"},
		Def{Code: "PROXY_CHECK_FAILED", Category: CategoryInternal, Status: 500, Retryable: true, Action: ActionRetry, Message: "代理检测记录保存失败", MessageEN: "Failed to save proxy probe record", Doc: "—"},
		Def{Code: "BILL_INTERNAL_ERROR", Category: CategoryInternal, Status: 500, Retryable: true, Action: ActionRetry, Message: "账单处理失败", MessageEN: "Billing processing failed", Hint: "请稍后重试；若持续出现，请把请求编号提供给管理员", HintEN: "Try again later; if it persists, give the request ID to an administrator", Doc: "—"},
		Def{Code: "BILL_ACCESS_DENIED", Category: CategoryUpstream, Status: 502, Action: ActionContactAdmin, Message: "平台拒绝访问", MessageEN: "Platform denied access", Hint: "请检查平台设置中的令牌及账号权限", HintEN: "Check the platform credentials and account permissions in settings", Doc: "账单查询 401/403"},
		Def{Code: "BILL_ACCOUNT_NOT_FOUND", Category: CategoryUpstream, Status: 502, Action: ActionCheckPlatform, Message: "平台未找到所选交付编号，或当前令牌无权访问", MessageEN: "Platform did not find the delivery ID, or the credential lacks access", Hint: "请核对账号关联和平台令牌", HintEN: "Verify account linkage and platform credentials", Doc: "账单查询 404"},
		Def{Code: "BILL_RATE_LIMITED", Category: CategoryRateLimit, Status: 429, Action: ActionWait, Message: "平台查询过于频繁", MessageEN: "Platform queries are too frequent", Hint: "请稍后重试", HintEN: "Try again later", Doc: "账单查询 429"},
		Def{Code: "BILL_UPSTREAM_ERROR", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "平台账单查询失败", MessageEN: "Platform billing query failed", Hint: "请检查查询范围或稍后重试", HintEN: "Check the query scope or try again later", Doc: "账单查询 5xx"},
		Def{Code: "BILL_QUERY_TIMEOUT", Category: CategoryUpstream, Status: 504, Retryable: true, Action: ActionRetry, Message: "账单查询已超时或取消", MessageEN: "Billing query timed out or was cancelled", Hint: "请稍后重试", HintEN: "Try again later", Doc: "账单查询超时"},
		Def{Code: "BILL_RESPONSE_ERROR", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "平台连接失败或账单响应格式异常", MessageEN: "Platform connection failed or billing response format is invalid", Hint: "请稍后重试", HintEN: "Try again later", Doc: "账单查询响应异常"},
		Def{Code: "RUN_ACTIVE", Category: CategoryConflict, Status: 409, Action: ActionWait, Message: "已有账单同步任务在进行", MessageEN: "A billing sync job is already running", Hint: "请等待当前任务结束", HintEN: "Wait for it to finish", Doc: "账单同步并发保护"},
		Def{Code: "INTERNAL_ERROR", Category: CategoryInternal, Status: 500, Retryable: true, Action: ActionRetry, Message: "服务处理请求时出错", MessageEN: "The service failed while handling the request", Hint: "请稍后重试；若持续出现，请把请求编号提供给管理员", HintEN: "Try again later; if it persists, give the request ID to an administrator", Doc: "未预期的服务端错误，原因只记录在日志；message 可说明失败的是哪一步", AllowCustomMessage: true},
		Def{Code: "STORAGE_UNAVAILABLE", Category: CategoryStorage, Status: 503, Retryable: true, Action: ActionRetry, Message: "数据存储暂时不可用", MessageEN: "Data storage is temporarily unavailable", Hint: "请稍后重试；若持续出现，请把请求编号提供给管理员", HintEN: "Try again later; if it persists, give the request ID to an administrator", Doc: "数据库忙、锁定、只读或磁盘已满；message 可说明失败的是哪一步", AllowCustomMessage: true},
		Def{Code: "SECRET_UNREADABLE", Category: CategoryConfig, Status: 503, Action: ActionContactAdmin, Message: "加密保存的信息无法读取或写入", MessageEN: "Encrypted data could not be read or written", Hint: "请检查服务的加密密钥配置；若密钥已更换，请重新填写相关信息", HintEN: "Check the encryption key configuration; if the key changed, re-enter the affected data", Doc: "details.secret 指明是哪类秘密：account_password、account_credentials、connection_token、proxy_password、import", AllowCustomMessage: true},
		Def{Code: "REQUEST_MALFORMED", Category: CategoryValidation, Status: 400, Action: ActionFixInput, Message: "请求内容格式不正确", MessageEN: "Request body format is invalid", Doc: "请求体无法解析为对象或含有不支持的字段", AllowCustomMessage: true},
		Def{Code: "QUERY_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "查询参数不正确", MessageEN: "Query parameters are invalid", Hint: "请检查分页、排序或筛选条件", HintEN: "Check pagination, sorting, or filters", Doc: "fields 列出每个有问题的查询参数", AllowCustomMessage: true},
		Def{Code: "USER_DISABLED", Category: CategoryAuth, Status: 401, Action: ActionLogin, Message: "当前账号已停用或不存在", MessageEN: "Account is disabled or does not exist", Hint: "请联系管理员或重新登录", HintEN: "Contact an administrator or sign in again", Doc: "会话有效但用户行已停用或删除"},
		Def{Code: "USER_INVALID", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "目标用户不可用", MessageEN: "Target user is not available", Hint: "请选择仍启用的用户", HintEN: "Select an enabled user", Doc: "资源分配：目标用户不存在或已停用", AllowCustomMessage: true},
		Def{Code: "PROXY_EXISTS", Category: CategoryConflict, Status: 409, Action: ActionFixInput, Message: "相同主机和端口的代理已存在", MessageEN: "A proxy with the same host and port already exists", Hint: "请改用已有代理，或更换主机/端口后再新建", HintEN: "Use the existing proxy or change host/port", Doc: "proxies.host+port 唯一约束"},
		Def{Code: "CONNECTION_EXISTS", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "平台连接已存在", MessageEN: "Platform connection already exists", Doc: "唯一约束冲突"},
		Def{Code: "ROLE_EXISTS", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "角色名称已存在", MessageEN: "Role name already exists", Doc: "唯一约束冲突"},
		Def{Code: "USER_EXISTS", Category: CategoryConflict, Status: 409, Action: ActionNone, Message: "账号已存在", MessageEN: "User already exists", Doc: "唯一约束冲突"},
		Def{Code: "ACCOUNT_DATES_REQUIRED", Category: CategoryValidation, Action: ActionFixInput, Message: "缺少注册日期或套餐日期", MessageEN: "Registration date or plan dates are required", Doc: "预检"},
		Def{Code: "REGISTER_LOCATION_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "注册地区不在可选范围内", MessageEN: "Registration region is not in the allowed list", Doc: "预检"},
		Def{Code: "REGISTER_TIME_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "注册日期格式不正确", MessageEN: "Registration date format is invalid", Doc: "预检"},
		Def{Code: "PLAN_START_TIME_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "套餐开始日期格式不正确", MessageEN: "Plan start date format is invalid", Doc: "预检"},
		Def{Code: "PLAN_END_TIME_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "套餐结束日期格式不正确", MessageEN: "Plan end date format is invalid", Doc: "预检"},
		Def{Code: "PLAN_DATE_RANGE_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "套餐结束日期须至少晚于开始日期一天", MessageEN: "Plan end date must be at least one day after the start date", Doc: "预检"},
		Def{Code: "REGISTER_DATE_RANGE_INVALID", Category: CategoryValidation, Action: ActionFixInput, Message: "注册日期不能晚于套餐开始日期", MessageEN: "Registration date cannot be after the plan start date", Doc: "预检"},
		Def{Code: "PROXY_REQUIRED", Category: CategoryValidation, Action: ActionFixInput, Message: "缺少可用代理", MessageEN: "An available proxy is required", Doc: "预检"},
		Def{Code: "DELIVERY_STATE_UNAVAILABLE", Category: CategoryValidation, Action: ActionFixInput, Message: "无法读取交付状态", MessageEN: "Could not read delivery state", Doc: "预检"},
		Def{Code: "PLATFORM_AUTH_FAILED", Category: CategoryUpstream, Status: 502, Action: ActionContactAdmin, Message: "平台拒绝了本次请求的身份验证", MessageEN: "Platform rejected authentication for this request", Hint: "请检查平台设置中的令牌及权限", HintEN: "Check platform credentials and permissions in settings", Doc: "上游 401/403", AllowCustomMessage: true},
		Def{Code: "PLATFORM_RESPONSE_INVALID", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "平台返回的内容无法识别", MessageEN: "Platform response could not be recognized", Hint: "请稍后重试", HintEN: "Try again later", Doc: "上游响应解析失败", AllowCustomMessage: true},
		Def{Code: "PLATFORM_UNAVAILABLE", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "平台暂时无法访问", MessageEN: "Platform is temporarily unavailable", Hint: "请稍后重试", HintEN: "Try again later", Doc: "上游 5xx/429/网络失败", AllowCustomMessage: true},
		Def{Code: "PLATFORM_QUERY_DENIED", Category: CategoryUpstream, Action: ActionContactAdmin, Message: "平台拒绝查询这些账号的数据", MessageEN: "Platform refused to query data for these accounts", Hint: "请联系供应商核实 OpenAPI 令牌的查询权限", HintEN: "Ask the supplier to verify OpenAPI credential query permissions", Doc: "指标/账单查询返回 404“账号不存在或无权访问”；本地无法修复"},
		Def{Code: "PLATFORM_REJECTED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "平台拒绝了本次上号", MessageEN: "Platform rejected this onboarding submission", Hint: "请核对账号资料及平台配置后重试", HintEN: "Verify account data and platform configuration, then retry", Doc: "details.upstream_status；message 可附平台摘要", AllowCustomMessage: true},
		Def{Code: "SUBMIT_OUTCOME_UNKNOWN", Status: 409, Category: CategoryConflict, Action: ActionCheckPlatform, Message: "上次上号结果待确认", MessageEN: "Previous onboarding outcome is unknown", Hint: "请先在平台核实，再决定是否重试", HintEN: "Verify on the platform first, then decide whether to retry", Doc: "请求发出后未收到可判定的结果", AllowCustomMessage: true},
		Def{Code: "WORKER_RESTART_UNKNOWN", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "服务重启前的上号结果待确认", MessageEN: "Onboarding outcome before service restart is unknown", Hint: "请先在平台核实", HintEN: "Verify on the platform first", Doc: "进程中断时正在运行的任务"},
		Def{Code: "WEB_LOGIN_FAILED", Category: CategoryUpstream, Status: 502, Action: ActionContactAdmin, Message: "网页后台登录失败", MessageEN: "Web console sign-in failed", Hint: "请检查平台连接里的网页登录账号和密码", HintEN: "Check web login username and password on the platform connection", Doc: "供应商网页后台 pubkey/login 返回 401 或两次登录后仍 401"},
		Def{Code: "WEB_FORBIDDEN", Category: CategoryUpstream, Status: 502, Action: ActionContactAdmin, Message: "网页后台拒绝读取", MessageEN: "Web console denied read access", Hint: "请确认该后台账号有查看权限", HintEN: "Confirm this console account has view permission", Doc: "网页后台读取接口返回 403"},
		Def{Code: "WEB_ENDPOINT_MISSING", Category: CategoryUpstream, Status: 502, Action: ActionContactAdmin, Message: "网页后台接口不存在", MessageEN: "Web console endpoint does not exist", Hint: "平台可能已改版，请联系维护者", HintEN: "The platform may have changed; contact maintainers", Doc: "网页后台读取接口返回 404"},
		Def{Code: "WEB_RATE_LIMITED", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionWait, Message: "网页后台限流", MessageEN: "Web console rate limited", Hint: "稍后自动重试", HintEN: "Will retry automatically", Doc: "网页后台返回 429"},
		Def{Code: "WEB_BILL_RANGE_MISMATCH", Category: CategoryUpstream, Status: 502, Retryable: true, Action: ActionRetry, Message: "平台返回的账单范围与请求不符", MessageEN: "Platform billing range does not match the request", Hint: "稍后自动重试", HintEN: "Will retry automatically", Doc: "/bill/query 的 range 与请求不一致，该批次丢弃"},
		Def{Code: "WEB_NOT_CONFIGURED", Category: CategoryValidation, Status: 422, Action: ActionFixInput, Message: "该平台连接未配置网页登录", MessageEN: "Web console login is not configured for this connection", Hint: "请在平台连接里填写网页登录账号和密码", HintEN: "Set web login username and password on the platform connection", Doc: "连接缺少 web_username/web_password"},
		Def{Code: "WEB_SUSPENDED", Category: CategoryUpstream, Status: 502, Action: ActionFixInput, Message: "网页通道已暂停：登录连续失败", MessageEN: "Web channel paused: repeated login failures", Hint: "请检查后台密码后重新保存，或点“测试登录”", HintEN: "Check the console password, save again, or use Test sign-in", Doc: "连续 3 次 WEB_LOGIN_FAILED 后暂停；重新保存凭证或测试登录成功即恢复"},
		Def{Code: "SYNC_IN_BACKOFF", Category: CategoryConflict, Status: 409, Action: ActionWait, Message: "同步正在退避等待中", MessageEN: "Sync is in backoff", Hint: "请稍后再试", HintEN: "Try again later", Doc: "details.next_attempt_at 为下次自动尝试时间"},
		Def{Code: "LOCAL_LINK_SAVE_FAILED", Category: CategoryStorage, Retryable: true, Action: ActionCheckPlatform, Message: "平台已接收，但本地关联保存失败", MessageEN: "Platform accepted the account but local linkage save failed", Hint: "请先核实平台记录，再补录关联", HintEN: "Verify on the platform first, then fix linkage locally", Doc: "—"},
		Def{Code: "ALREADY_LINKED", Status: 409, Category: CategoryConflict, Action: ActionNone, Message: "账号已在该平台上号", MessageEN: "Account is already onboarded on this platform", Hint: "无需重复提交", HintEN: "No need to submit again", Doc: "—"},
		Def{Code: "SUBMIT_IN_PROGRESS", Status: 409, Category: CategoryConflict, Action: ActionWait, Message: "当前上号任务仍在执行", MessageEN: "Onboarding job is still running", Hint: "请等待结果", HintEN: "Wait for the result", Doc: "—"},
		Def{Code: "UNSUPPORTED_JOB", Category: CategoryInternal, Action: ActionNone, Message: "不支持的任务类型", MessageEN: "Unsupported job type", Doc: "—"},
		Def{Code: "JOB_PAYLOAD_INVALID", Category: CategoryInternal, Action: ActionNone, Message: "任务参数无法读取", MessageEN: "Job parameters could not be read", Doc: "—"},
		Def{Code: "CONNECTION_UNREADABLE", Category: CategoryConfig, Action: ActionContactAdmin, Message: "平台令牌无法读取", MessageEN: "Platform credential could not be read", Hint: "请在平台设置中重新填写令牌", HintEN: "Re-enter the credential in platform settings", Doc: "异步结果：令牌解密失败（密钥更换或数据损坏）"},
		Def{Code: "CONNECTION_CHANGED", Category: CategoryConflict, Action: ActionRetry, Message: "平台连接配置已变化", MessageEN: "Platform connection configuration changed", Hint: "请重新发起同步", HintEN: "Start sync again", Doc: "账单同步项：任务执行期间连接被修改"},
		Def{Code: "TIMEZONE_UNUSABLE", Category: CategoryConfig, Action: ActionContactAdmin, Message: "平台连接的时区无法使用", MessageEN: "Platform connection timezone is unusable", Hint: "请在平台设置中修正时区", HintEN: "Fix the timezone in platform settings", Doc: "账单同步项：连接时区无效"},
		Def{Code: "WINDOW_EXPIRED", Category: CategoryUpstream, Action: ActionNone, Message: "日期已超出平台可查窗口", MessageEN: "Date is outside the platform query window", Doc: "账单同步项"},
		Def{Code: "UPSTREAM_HTTP_401", Category: CategoryUpstream, Action: ActionContactAdmin, Message: "平台拒绝了本次请求的身份验证", MessageEN: "Platform rejected authentication for this request", Hint: "请检查平台设置中的令牌", HintEN: "Check the platform credential in settings", Doc: "账单同步项：上游 401"},
		Def{Code: "UPSTREAM_HTTP_403", Category: CategoryUpstream, Action: ActionContactAdmin, Message: "平台拒绝访问", MessageEN: "Platform denied access", Hint: "请检查平台令牌的权限", HintEN: "Check platform credential permissions", Doc: "账单同步项：上游 403"},
		Def{Code: "CREDENTIAL_UNREADABLE", Category: CategoryConfig, Action: ActionFixInput, Message: "已保存的凭证无法读取", MessageEN: "Saved credentials could not be read", Hint: "请重新填写凭证", HintEN: "Re-enter credentials", Doc: "阶段 2 并入 SECRET_UNREADABLE"},
		Def{Code: "PASSWORD_UNREADABLE", Category: CategoryConfig, Action: ActionFixInput, Message: "已保存的密码无法读取", MessageEN: "Saved password could not be read", Hint: "请重新填写密码", HintEN: "Re-enter the password", Doc: "阶段 2 并入 SECRET_UNREADABLE"},
		Def{Code: "METADATA_UNREADABLE", Category: CategoryConfig, Action: ActionFixInput, Message: "补充信息无法读取", MessageEN: "Optional metadata could not be read", Hint: "请重新填写补充信息", HintEN: "Re-enter optional metadata", Doc: "—"},
		Def{Code: "ACCEPTED_PENDING_VERIFICATION", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台已接收，等待平台核验", MessageEN: "Accepted by platform; waiting for platform verification", Doc: "非错误，统一文案"},
		Def{Code: "PROXY_PROBE_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionRetry, Message: "历史任务的本机代理检测失败", MessageEN: "Local proxy probe failed for a historical job", Hint: "当前版本可重新提交上号", HintEN: "You can submit onboarding again in the current version", Doc: "旧任务码"},
		Def{Code: "RETRY_EXHAUSTED", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "多次重试后仍未成功", MessageEN: "Still unsuccessful after multiple retries", Hint: "请核实平台状态后再手动重试", HintEN: "Verify platform status, then retry manually", Doc: "账单同步项"},
		Def{Code: "ACCOUNT_LINK_CHANGED", Category: CategoryConflict, Action: ActionNone, Message: "账号与平台的关联已变化", MessageEN: "Account linkage to the platform changed", Hint: "请刷新后重新选择", HintEN: "Refresh and select again", Doc: "账单同步项"},
		Def{Code: "UPSTREAM_UNAVAILABLE", Category: CategoryUpstream, Retryable: true, Action: ActionRetry, Message: "平台暂时无法访问", MessageEN: "Platform is temporarily unavailable", Hint: "请稍后重试", HintEN: "Try again later", Doc: "账单同步项"},
		Def{Code: "BILL_RESPONSE_INVALID", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台返回的账单数据无法识别", MessageEN: "Platform billing data could not be recognized", Doc: "账单同步项；来自 supplier 包"},
		Def{Code: "BILL_RANGE_MISMATCH", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台返回的账单日期范围与请求不一致", MessageEN: "Platform billing date range does not match the request", Doc: "账单同步项；来自 supplier 包"},
		Def{Code: "BILL_ID_MISMATCH", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台返回的账号编号与请求不一致", MessageEN: "Platform account ID does not match the request", Doc: "账单同步项；来自 supplier 包"},
		Def{Code: "BILL_ROW_INVALID", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台返回的账单行格式不正确", MessageEN: "Platform billing row format is invalid", Doc: "账单同步项；来自 supplier 包"},
		Def{Code: "BILL_COST_INVALID", Category: CategoryUpstream, Action: ActionCheckPlatform, Message: "平台返回的费用数值不正确", MessageEN: "Platform cost value is invalid", Doc: "账单同步项；来自 supplier 包"},
		Def{Code: "PROXY_TIMEOUT", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "代理检测超时或已取消", MessageEN: "Proxy probe timed out or was cancelled", Hint: "details.stage 为所处阶段", HintEN: "See details.stage for the current stage", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_AUTH_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "目标代理认证失败", MessageEN: "Target proxy authentication failed", Hint: "请检查用户名和密码", HintEN: "Check username and password", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_CONNECT_DENIED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "目标代理拒绝连接", MessageEN: "Target proxy refused the connection", Hint: "details.upstream_status 为代理返回的状态", HintEN: "See details.upstream_status for the proxy response status", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_CONNECT_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "无法连接目标代理", MessageEN: "Could not connect to target proxy", Hint: "若代理需要境外来源 IP，请配置前置代理", HintEN: "Configure an upstream proxy if the target requires a foreign egress IP", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_HTTP_ERROR", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "经目标代理访问检测网站返回错误状态", MessageEN: "Probe site returned an error status via target proxy", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_REQUEST_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "经目标代理访问检测网站失败", MessageEN: "Failed to reach probe site via target proxy", Hint: "请检查目标代理是否允许访问外网", HintEN: "Check whether the target proxy allows outbound internet access", Doc: "代理检测阶段码"},
		Def{Code: "TARGET_RESPONSE_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "检测网站响应读取失败", MessageEN: "Failed to read probe site response", Doc: "代理检测阶段码"},
		Def{Code: "UPSTREAM_AUTH_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "前置代理认证失败", MessageEN: "Upstream proxy authentication failed", Hint: "请检查前置代理的用户名和密码", HintEN: "Check upstream proxy username and password", Doc: "代理检测阶段码"},
		Def{Code: "UPSTREAM_CONNECT_DENIED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "前置代理拒绝连接目标代理", MessageEN: "Upstream proxy refused connection to target proxy", Hint: "details.upstream_status 为前置代理返回的状态", HintEN: "See details.upstream_status for the upstream response status", Doc: "代理检测阶段码"},
		Def{Code: "UPSTREAM_CONNECT_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "无法连接前置代理", MessageEN: "Could not connect to upstream proxy", Hint: "请检查本机代理是否运行及端口是否正确", HintEN: "Check that the local proxy is running and the port is correct", Doc: "代理检测阶段码"},
		Def{Code: "UPSTREAM_TLS_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "前置代理安全握手失败", MessageEN: "Upstream proxy TLS handshake failed", Hint: "请检查证书和协议", HintEN: "Check certificate and protocol settings", Doc: "代理检测阶段码"},
		Def{Code: "UPSTREAM_TUNNEL_FAILED", Category: CategoryUpstream, Retryable: true, Action: ActionFixInput, Message: "前置代理无法建立到目标代理的隧道", MessageEN: "Upstream proxy could not open a tunnel to the target proxy", Hint: "请检查前置服务、节点与访问规则", HintEN: "Check upstream service, nodes, and access rules", Doc: "代理检测阶段码"},
		Def{Code: "NETWORK", Category: CategoryInternal, Retryable: true, Action: ActionRetry, Message: "无法连接服务", MessageEN: "Cannot reach the service", Hint: "请检查服务是否运行或网络是否正常", HintEN: "Check that the service is running and the network is healthy", Doc: "仅前端产生"},
		Def{Code: "TIMEOUT", Category: CategoryInternal, Retryable: true, Action: ActionRetry, Message: "请求超时", MessageEN: "Request timed out", Hint: "请稍后重试", HintEN: "Try again later", Doc: "仅前端产生"},
		Def{Code: "RESPONSE_INVALID", Category: CategoryInternal, Retryable: true, Action: ActionRetry, Message: "服务返回的内容无法识别", MessageEN: "Service response could not be recognized", Hint: "请刷新页面后重试", HintEN: "Refresh the page and try again", Doc: "仅前端产生"},
	)
}

// Code constants so callers never spell a code by hand.
const (
	CodeAuthRequired                = "AUTH_REQUIRED"
	CodeAuthInvalid                 = "AUTH_INVALID"
	CodeAuthRateLimited             = "AUTH_RATE_LIMITED"
	CodeCaptchaInvalid              = "CAPTCHA_INVALID"
	CodeCsrfFailed                  = "CSRF_FAILED"
	CodeOriginFailed                = "ORIGIN_FAILED"
	CodePermissionDenied            = "PERMISSION_DENIED"
	CodeOnboardDisabled             = "ONBOARD_DISABLED"
	CodeOnboardOutsideWindow        = "ONBOARD_OUTSIDE_WINDOW"
	CodeOnboardDailyLimit           = "ONBOARD_DAILY_LIMIT"
	CodePayloadTooLarge             = "PAYLOAD_TOO_LARGE"
	CodeMethodNotAllowed            = "METHOD_NOT_ALLOWED"
	CodeQueryScopeTooLarge          = "QUERY_SCOPE_TOO_LARGE"
	CodeValidationFailed            = "VALIDATION_FAILED"
	CodePasswordRequired            = "PASSWORD_REQUIRED"
	CodePasswordInvalid             = "PASSWORD_INVALID"
	CodeAccountRequired             = "ACCOUNT_REQUIRED"
	CodeAccountWhitespace           = "ACCOUNT_WHITESPACE"
	CodeAccountEmailInvalid         = "ACCOUNT_EMAIL_INVALID"
	CodePlanInvalid                 = "PLAN_INVALID"
	CodePlanRequired                = "PLAN_REQUIRED"
	CodeAuthJsonInvalid             = "AUTH_JSON_INVALID"
	CodeCredentialsRequired         = "CREDENTIALS_REQUIRED"
	CodeCredentialsIncomplete       = "CREDENTIALS_INCOMPLETE"
	CodeCredentialExpired           = "CREDENTIAL_EXPIRED"
	CodePlatformConnectionRequired  = "PLATFORM_CONNECTION_REQUIRED"
	CodePreflightBlocked            = "PREFLIGHT_BLOCKED"
	CodeProxyInvalid                = "PROXY_INVALID"
	CodeProxyUnreachable            = "PROXY_UNREACHABLE"
	CodeProxySettingsInvalid        = "PROXY_SETTINGS_INVALID"
	CodeOptionalMetadataInvalid     = "OPTIONAL_METADATA_INVALID"
	CodeOauthResultInvalid          = "OAUTH_RESULT_INVALID"
	CodeOauthProxyInvalid           = "OAUTH_PROXY_INVALID"
	CodeOauthProxyUnreachable       = "OAUTH_PROXY_UNREACHABLE"
	CodeOauthSupplierRejected       = "OAUTH_SUPPLIER_REJECTED"
	CodeOauthIdentityRejected       = "OAUTH_IDENTITY_REJECTED"
	CodeConnectionInvalid           = "CONNECTION_INVALID"
	CodeConnectionUnreadable        = "CONNECTION_UNREADABLE"
	CodeConnectionChanged           = "CONNECTION_CHANGED"
	CodeTimezoneUnusable            = "TIMEZONE_UNUSABLE"
	CodeWindowExpired               = "WINDOW_EXPIRED"
	CodeConnectionDisabled          = "CONNECTION_DISABLED"
	CodeAccountLinkMissing          = "ACCOUNT_LINK_MISSING"
	CodeNoLinkedAccounts            = "NO_LINKED_ACCOUNTS"
	CodeNoRetryItems                = "NO_RETRY_ITEMS"
	CodeSyncScopeTooLarge           = "SYNC_SCOPE_TOO_LARGE"
	CodeUpstreamIdInvalid           = "UPSTREAM_ID_INVALID"
	CodeBillAccountAmbiguous        = "BILL_ACCOUNT_AMBIGUOUS"
	CodeBillAccountInvalid          = "BILL_ACCOUNT_INVALID"
	CodeBillAccountLimit            = "BILL_ACCOUNT_LIMIT"
	CodeBillAccountUnlinked         = "BILL_ACCOUNT_UNLINKED"
	CodeBillRangeExpired            = "BILL_RANGE_EXPIRED"
	CodeBillRangeInvalid            = "BILL_RANGE_INVALID"
	CodeBillWindowInvalid           = "BILL_WINDOW_INVALID"
	CodeNotFound                    = "NOT_FOUND"
	CodeOauthSessionExpired         = "OAUTH_SESSION_EXPIRED"
	CodeImportExpired               = "IMPORT_EXPIRED"
	CodeVersionConflict             = "VERSION_CONFLICT"
	CodeAccountExists               = "ACCOUNT_EXISTS"
	CodeIdempotencyConflict         = "IDEMPOTENCY_CONFLICT"
	CodeArchived                    = "ARCHIVED"
	CodeAccountDelivered            = "ACCOUNT_DELIVERED"
	CodeAccountInProgress           = "ACCOUNT_IN_PROGRESS"
	CodeOauthSessionConflict        = "OAUTH_SESSION_CONFLICT"
	CodeProxyInUse                  = "PROXY_IN_USE"
	CodeConnectionInUse             = "CONNECTION_IN_USE"
	CodeRoleInUse                   = "ROLE_IN_USE"
	CodeRoleImmutable               = "ROLE_IMMUTABLE"
	CodeLastAdmin                   = "LAST_ADMIN"
	CodeSelfDelete                  = "SELF_DELETE"
	CodeSelfDemotion                = "SELF_DEMOTION"
	CodeSelfDisable                 = "SELF_DISABLE"
	CodeRateLimited                 = "RATE_LIMITED"
	CodeOauthBusy                   = "OAUTH_BUSY"
	CodeOauthRateLimited            = "OAUTH_RATE_LIMITED"
	CodeOauthExchangeFailed         = "OAUTH_EXCHANGE_FAILED"
	CodeOauthRetryable              = "OAUTH_RETRYABLE"
	CodeEncryptionKeyRequired       = "ENCRYPTION_KEY_REQUIRED"
	CodeOauthStartFailed            = "OAUTH_START_FAILED"
	CodeProxyCheckFailed            = "PROXY_CHECK_FAILED"
	CodeBillInternalError           = "BILL_INTERNAL_ERROR"
	CodeInternalError               = "INTERNAL_ERROR"
	CodeStorageUnavailable          = "STORAGE_UNAVAILABLE"
	CodeSecretUnreadable            = "SECRET_UNREADABLE"
	CodeRequestMalformed            = "REQUEST_MALFORMED"
	CodeQueryInvalid                = "QUERY_INVALID"
	CodeUserDisabled                = "USER_DISABLED"
	CodeUserInvalid                 = "USER_INVALID"
	CodeProxyExists                 = "PROXY_EXISTS"
	CodeConnectionExists            = "CONNECTION_EXISTS"
	CodeRoleExists                  = "ROLE_EXISTS"
	CodeUserExists                  = "USER_EXISTS"
	CodeBillAccessDenied            = "BILL_ACCESS_DENIED"
	CodeBillAccountNotFound         = "BILL_ACCOUNT_NOT_FOUND"
	CodeBillRateLimited             = "BILL_RATE_LIMITED"
	CodeBillUpstreamError           = "BILL_UPSTREAM_ERROR"
	CodeBillQueryTimeout            = "BILL_QUERY_TIMEOUT"
	CodeBillResponseError           = "BILL_RESPONSE_ERROR"
	CodeRunActive                   = "RUN_ACTIVE"
	CodeAccountDatesRequired        = "ACCOUNT_DATES_REQUIRED"
	CodeRegisterLocationInvalid     = "REGISTER_LOCATION_INVALID"
	CodeRegisterTimeInvalid         = "REGISTER_TIME_INVALID"
	CodePlanStartTimeInvalid        = "PLAN_START_TIME_INVALID"
	CodePlanEndTimeInvalid          = "PLAN_END_TIME_INVALID"
	CodePlanDateRangeInvalid        = "PLAN_DATE_RANGE_INVALID"
	CodeRegisterDateRangeInvalid    = "REGISTER_DATE_RANGE_INVALID"
	CodeProxyRequired               = "PROXY_REQUIRED"
	CodeDeliveryStateUnavailable    = "DELIVERY_STATE_UNAVAILABLE"
	CodePlatformRejected            = "PLATFORM_REJECTED"
	CodePlatformQueryDenied         = "PLATFORM_QUERY_DENIED"
	CodePlatformAuthFailed          = "PLATFORM_AUTH_FAILED"
	CodePlatformResponseInvalid     = "PLATFORM_RESPONSE_INVALID"
	CodePlatformUnavailable         = "PLATFORM_UNAVAILABLE"
	CodeSubmitOutcomeUnknown        = "SUBMIT_OUTCOME_UNKNOWN"
	CodeWorkerRestartUnknown        = "WORKER_RESTART_UNKNOWN"
	CodeLocalLinkSaveFailed         = "LOCAL_LINK_SAVE_FAILED"
	CodeWebLoginFailed              = "WEB_LOGIN_FAILED"
	CodeWebForbidden                = "WEB_FORBIDDEN"
	CodeWebEndpointMissing          = "WEB_ENDPOINT_MISSING"
	CodeWebRateLimited              = "WEB_RATE_LIMITED"
	CodeWebBillRangeMismatch        = "WEB_BILL_RANGE_MISMATCH"
	CodeWebNotConfigured            = "WEB_NOT_CONFIGURED"
	CodeWebSuspended                = "WEB_SUSPENDED"
	CodeSyncInBackoff               = "SYNC_IN_BACKOFF"
	CodeAlreadyLinked               = "ALREADY_LINKED"
	CodeSubmitInProgress            = "SUBMIT_IN_PROGRESS"
	CodeUnsupportedJob              = "UNSUPPORTED_JOB"
	CodeJobPayloadInvalid           = "JOB_PAYLOAD_INVALID"
	CodeCredentialUnreadable        = "CREDENTIAL_UNREADABLE"
	CodePasswordUnreadable          = "PASSWORD_UNREADABLE"
	CodeMetadataUnreadable          = "METADATA_UNREADABLE"
	CodeAcceptedPendingVerification = "ACCEPTED_PENDING_VERIFICATION"
	CodeProxyProbeFailed            = "PROXY_PROBE_FAILED"
	CodeRetryExhausted              = "RETRY_EXHAUSTED"
	CodeAccountLinkChanged          = "ACCOUNT_LINK_CHANGED"
	CodeUpstreamUnavailable         = "UPSTREAM_UNAVAILABLE"
	CodeBillResponseInvalid         = "BILL_RESPONSE_INVALID"
	CodeBillRangeMismatch           = "BILL_RANGE_MISMATCH"
	CodeBillIdMismatch              = "BILL_ID_MISMATCH"
	CodeBillRowInvalid              = "BILL_ROW_INVALID"
	CodeBillCostInvalid             = "BILL_COST_INVALID"
	CodeProxyTimeout                = "PROXY_TIMEOUT"
	CodeTargetAuthFailed            = "TARGET_AUTH_FAILED"
	CodeTargetConnectDenied         = "TARGET_CONNECT_DENIED"
	CodeTargetConnectFailed         = "TARGET_CONNECT_FAILED"
	CodeTargetHttpError             = "TARGET_HTTP_ERROR"
	CodeTargetRequestFailed         = "TARGET_REQUEST_FAILED"
	CodeTargetResponseFailed        = "TARGET_RESPONSE_FAILED"
	CodeUpstreamAuthFailed          = "UPSTREAM_AUTH_FAILED"
	CodeUpstreamConnectDenied       = "UPSTREAM_CONNECT_DENIED"
	CodeUpstreamConnectFailed       = "UPSTREAM_CONNECT_FAILED"
	CodeUpstreamTlsFailed           = "UPSTREAM_TLS_FAILED"
	CodeUpstreamTunnelFailed        = "UPSTREAM_TUNNEL_FAILED"
	CodeNetwork                     = "NETWORK"
	CodeTimeout                     = "TIMEOUT"
	CodeResponseInvalid             = "RESPONSE_INVALID"
)
