// JSON 战斗策略编辑器使用的无副作用工具函数集中在这里，避免主组件继续堆积格式处理代码。

// 统一读取接口响应中的对象数据，兼容 axios 响应和直接返回对象两种形式。
export const normalizeResponseData = (response) =>
  response?.data && typeof response.data === "object" ? response.data : {};

// 从不同层级的错误对象中提取后端错误码，便于请求层显示稳定的用户提示。
export const getApiErrorCode = (error) => {
  const source = error?.response?.data?.data || error?.response?.data || error?.data || error || {};
  return String(source?.errorCode || source?.error_code || error?.errorCode || error?.error_code || "").toUpperCase();
};

// 将后端错误码和网关状态转换成用户可以直接执行的中文处理建议。
// 提取 AI 接口的结构化错误明细，供提示与失败草稿修复共用。
export const extractAIErrorDetails = (error) => {
  const source = error?.response?.data?.data || error?.response?.data || error?.data || {};
  return {
    errorCode: getApiErrorCode(error),
    summary: String(source?.summary || source?.message || source?.error || error?.message || ''),
    detailMessage: String(source?.detailMessage || source?.rawMessage || source?.message || source?.error || error?.message || error?.error || ''),
    diagnostics: Array.isArray(source?.diagnostics) ? source.diagnostics : [],
    failedDraft: source?.failedDraft && typeof source.failedDraft === 'object' ? source.failedDraft : null,
    warnings: Array.isArray(source?.warnings) ? source.warnings : [],
    retryAfterSeconds: Number(source?.retry_after_seconds ?? error?.retry_after_seconds) || 0,
  };
};

export const requestErrorMessage = (error, fallback) => {
  const details = extractAIErrorDetails(error);
  const responseData = error?.response?.data?.data || error?.response?.data || {};
  const rawMessage = details.detailMessage || String(error?.msg || "");
  const statusCode = Number(responseData?.statusCode || error?.statusCode || error?.response?.status || error?.status || 0);
  const errorCode = getApiErrorCode(error);
  const guidance = {
    AI_CONFIG_ERROR: "AI 服务尚未配置或配置无效，请先在设置中完成 AI 服务配置后再生成。",
    PANEL_CONTEXT_MISSING: "没有读取到可用的角色面板上下文，请先加载角色面板或刷新望月 UID，再重试。",
    AI_OUTPUT_INVALID: "AI 返回的策略结构不完整，请保留当前输入并重试；仍失败时可使用降档快速重试。",
    AI_REPAIR_FAILED: "AI 生成结果校验失败且自动修复未完成，请按原参数重试，或降低思考等级后快速重试。",
    AI_UPSTREAM_BAD_GATEWAY: "AI 上游服务暂时不可用，请稍后按原参数重试；当前策略没有被修改。",
    AI_UPSTREAM_TIMEOUT: "AI 上游服务响应超时，请稍后重试或使用降档快速重试；当前策略没有被修改。",
  };
  if (guidance[errorCode]) return rawMessage && rawMessage !== guidance[errorCode] ? `${guidance[errorCode]}（${rawMessage}）` : guidance[errorCode];
  if (
    statusCode === 504 ||
    errorCode === "AI_UPSTREAM_TIMEOUT" ||
    /status code:\s*504|gateway timeout|origin_gateway_timeout/iu.test(rawMessage)
  ) {
    const retryAfter = Number(error?.retry_after_seconds) || 120;
    return `上游 AI 网关暂时超时，请等待至少 ${retryAfter} 秒后重试；当前策略没有被修改。`;
  }
  return rawMessage || fallback;
};

// 将 AI 返回的策略名称整理成 Windows 和 BetterGI 都能使用的文件名。
export const normalizeRecommendedFileName = (value) => {
  const normalized = String(value ?? "")
    .replace(/\.json$/iu, "")
    .replace(/[<>:"/\\|?*\u0000-\u001f]/gu, "-")
    .replace(/[. ]+$/u, "")
    .replace(/\s+/gu, " ")
    .trim()
    .slice(0, 80)
    .trim();
  if (!normalized || /^(con|prn|aux|nul|com[1-9]|lpt[1-9])(?:\.|$)/iu.test(normalized)) return "AI战斗策略";
  return normalized;
};

// 统一兼容旧数组和新预填对象，保留完整名单、来源、UID 与 nonce。
export const normalizePrefillTeam = (value) => {
  const objectValue = value && !Array.isArray(value) && typeof value === "object" ? value : {};
  const names = Array.isArray(value) ? value : (objectValue.team || objectValue.characterNames || []);
  const normalizedNames = [...new Set((Array.isArray(names) ? names : []).map((name) => String(name || "").trim()).filter(Boolean))].slice(0, 4);
  return {
    nonce: Number(objectValue.nonce) || 0,
    source: objectValue.source === "moongazer" ? "moongazer" : "mys",
    uid: String(objectValue.uid || "").trim(),
    mysSelection: objectValue.mysSelection && typeof objectValue.mysSelection === "object" ? { ...objectValue.mysSelection } : null,
    team: normalizedNames,
    // 旧版本只传角色数组时用角色名生成稳定的默认策略名称。
    teamName: String(objectValue.teamName || "").trim() || normalizedNames.join("·"),
  };
};

// 生成预填队伍默认文件名，保持现有文件名过滤规则和回退名称不变。
export const sanitizePrefillFileName = (value, fallback = "战斗策略") =>
  String(value || "").replace(/[\\/:*?"<>|]/gu, "").trim().slice(0, 80) || fallback;

// 深拷贝 JSON 请求快照，失败时返回调用方提供的回退值以保持输入安全。
export const cloneJsonValue = (value, fallback = value) => {
  try {
    return JSON.parse(JSON.stringify(value));
  } catch {
    return fallback;
  }
};
