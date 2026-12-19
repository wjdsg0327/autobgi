// AI 推荐队伍接口模块，使用 fetch 直接消费同源 SSE 流。

const TEAM_RECOMMEND_ENDPOINT = "/api/team-recommend/stream";
const MOONGAZER_ROSTER_ENDPOINT = "/api/team-recommend/moongazer-roster";

// 从不同版本的错误响应中提取稳定的接口错误信息。
const readErrorPayload = async (response) => {
  const text = await response.text().catch(() => "");
  try {
    const payload = text ? JSON.parse(text) : {};
    return {
      code: String(payload?.code || payload?.error_code || "HTTP_ERROR"),
      message: String(payload?.message || payload?.error || `请求失败（${response.status}）`),
    };
  } catch {
    return {
      code: "HTTP_ERROR",
      message: text || `请求失败（${response.status}）`,
    };
  }
};

// 读取指定望月账号和快照的真实角色目录，快照为空时让后端按最新快照处理。
export const fetchMoongazerRoster = async ({ uid, snapshotId = null, signal } = {}) => {
  const params = new URLSearchParams();
  const normalizedUid = String(uid || "").trim();
  if (normalizedUid) params.set("uid", normalizedUid);
  if (snapshotId != null) params.set("snapshotId", String(snapshotId));
  const token = localStorage.getItem("aBgiToken") || "";
  const response = await fetch(`${MOONGAZER_ROSTER_ENDPOINT}?${params.toString()}`, {
    method: "GET",
    headers: token ? { Authorization: token } : {},
    signal,
  });
  if (!response.ok) {
    const error = await readErrorPayload(response);
    const cause = new Error(error.message);
    cause.code = error.code;
    throw cause;
  }
  return response.json();
};

// 每个 SSE 事件只在空行处提交，兼容跨 chunk 的 event、data 和 UTF-8 字符。
const createSseParser = (onEvent) => {
  let eventName = "message";
  let dataLines = [];
  let lineBuffer = "";

  const dispatch = () => {
    if (!dataLines.length) {
      eventName = "message";
      return;
    }
    const rawData = dataLines.join("\n");
    dataLines = [];
    const currentEvent = eventName;
    eventName = "message";
    let data = {};
    try {
      data = rawData ? JSON.parse(rawData) : {};
    } catch {
      data = { message: rawData };
    }
    onEvent(currentEvent, data);
  };

  const pushText = (text) => {
    lineBuffer += text;
    let lineEnd = lineBuffer.indexOf("\n");
    while (lineEnd >= 0) {
      let line = lineBuffer.slice(0, lineEnd);
      lineBuffer = lineBuffer.slice(lineEnd + 1);
      if (line.endsWith("\r")) line = line.slice(0, -1);
      if (!line) {
        dispatch();
      } else if (line.startsWith(":")) {
        // SSE 注释是心跳内容，不影响当前事件。
      } else {
        const separator = line.indexOf(":");
        const field = separator < 0 ? line : line.slice(0, separator);
        const value = separator < 0 ? "" : line.slice(separator + 1).replace(/^ /u, "");
        if (field === "event") eventName = value || "message";
        if (field === "data") dataLines.push(value);
      }
      lineEnd = lineBuffer.indexOf("\n");
    }
  };

  const finish = () => {
    if (lineBuffer) {
      pushText("\n");
    }
    dispatch();
  };

  return { pushText, finish };
};

// 发起推荐并把 progress、result、error、done 事件交给页面处理。
export const streamTeamRecommendation = async (payload, { signal, onEvent } = {}) => {
  const token = localStorage.getItem("aBgiToken") || "";
  const response = await fetch(TEAM_RECOMMEND_ENDPOINT, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: token } : {}),
    },
    body: JSON.stringify(payload),
    signal,
  });

  if (!response.ok) {
    const error = await readErrorPayload(response);
    const cause = new Error(error.message);
    cause.code = error.code;
    throw cause;
  }
  if (!response.body) {
    const cause = new Error("后端没有返回可读取的推荐流");
    cause.code = "EMPTY_STREAM";
    throw cause;
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder("utf-8");
  const parser = createSseParser((eventName, data) => onEvent?.(eventName, data));
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      parser.pushText(decoder.decode(value, { stream: true }));
    }
    parser.pushText(decoder.decode());
    parser.finish();
  } finally {
    reader.releaseLock();
  }
};

