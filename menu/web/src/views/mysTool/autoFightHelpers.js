// 自动战斗策略的响应规范化、文本解析和行编辑逻辑按业务域集中维护。
export const normalizeAutoFightResponseList = (response) => {
  if (Array.isArray(response?.data)) {
    return response.data;
  }
  return Array.isArray(response) ? response : [];
};

export const normalizeAutoFightResponseData = (response) =>
  response?.data && typeof response.data === "object" ? response.data : {};

export const normalizeAutoFightCharacterNames = (names) => {
  const rawNames = Array.isArray(names) ? names : names ? [names] : [];
  const seen = new Set();
  return rawNames
    .map((name) => String(name || "").trim())
    .filter((name) => {
      if (!name || seen.has(name)) {
        return false;
      }
      seen.add(name);
      return true;
    });
};

export const filterAutoFightCharacterOption = (input, option) => {
  const keyword = String(input || "").toLowerCase();
  const label = String(option?.label || option?.value || "").toLowerCase();
  return label.includes(keyword);
};

export const normalizeAutoFightContentNewlines = (content) =>
  String(content || "").replace(/\r\n/g, "\n").replace(/\r/g, "\n");

export const isAutoFightLineForCharacter = (line, characterName) => {
  const name = String(characterName || "").trim();
  if (!name) {
    return false;
  }
  const trimmedStart = String(line || "").trimStart();
  if (!trimmedStart.startsWith(name)) {
    return false;
  }
  const rest = trimmedStart.slice(name.length);
  return rest === "" || /^\s/.test(rest);
};

export const findAutoFightLineIndex = (lines, characterName) =>
  lines.findIndex((line) => isAutoFightLineForCharacter(line, characterName));

export const splitAutoFightActionText = (actionText) => {
  const result = [];
  let current = "";
  let depth = 0;

  for (const char of String(actionText || "")) {
    if (char === "(") {
      depth += 1;
      current += char;
      continue;
    }
    if (char === ")") {
      depth = Math.max(0, depth - 1);
      current += char;
      continue;
    }
    if (char === "," && depth === 0) {
      const item = current.trim();
      if (item) {
        result.push(item);
      }
      current = "";
      continue;
    }
    current += char;
  }

  const tail = current.trim();
  if (tail) {
    result.push(tail);
  }
  return result;
};

export const splitAutoFightLineActionAndComment = (actionAndComment) => {
  const text = String(actionAndComment || "").trim();
  const commentIndex = text.indexOf("//");
  if (commentIndex < 0) {
    return { actionText: text, comment: "" };
  }
  return {
    actionText: text.slice(0, commentIndex).trim(),
    comment: text.slice(commentIndex).trim(),
  };
};

export const getAutoFightStrategyLineInfo = (content, characterName) => {
  const name = String(characterName || "").trim();
  if (!name) {
    return { exists: false, line: "", lineIndex: -1, actions: [] };
  }
  const lines = normalizeAutoFightContentNewlines(content).split("\n");
  const lineIndex = findAutoFightLineIndex(lines, name);
  if (lineIndex < 0) {
    return { exists: false, line: "", lineIndex, actions: [] };
  }

  const line = lines[lineIndex] || "";
  const trimmedStart = line.trimStart();
  const rest = trimmedStart.slice(name.length);
  const { actionText, comment } = splitAutoFightLineActionAndComment(rest);
  return {
    exists: true,
    line,
    lineIndex,
    actionText,
    comment,
    actions: splitAutoFightActionText(actionText),
  };
};

export const appendAutoFightActionToLine = (line, characterName, actionText) => {
  const name = String(characterName || "").trim();
  const rawLine = String(line || "");
  const trimmedStart = rawLine.trimStart();
  const leadingSpace = rawLine.slice(0, rawLine.length - trimmedStart.length);
  const rest = trimmedStart.slice(name.length);
  const { actionText: existingActions, comment } =
    splitAutoFightLineActionAndComment(rest);
  const nextActions = existingActions
    ? `${existingActions},${actionText}`
    : actionText;
  return `${leadingSpace}${name} ${nextActions}${
    comment ? ` ${comment}` : ""
  }`;
};

