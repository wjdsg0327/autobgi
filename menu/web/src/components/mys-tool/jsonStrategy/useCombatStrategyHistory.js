import { computed, nextTick, reactive, watch } from "vue";

// 为策略编辑器提供快照式撤销/重做，调用方继续持有原有响应式数据和状态关系。
export const useCombatStrategyHistory = ({
  strategyActions,
  preActions,
  configItems,
  strategyInfo,
  documentExtras,
  infoExtras,
  selectedActionId,
}) => {
  // 限制历史长度，避免长时间编辑造成内存持续增长。
  const HISTORY_LIMIT = 60;
  const history = reactive({ stack: [], pointer: -1, suspend: false, timer: null });
  const canUndo = computed(() => history.pointer > 0);
  const canRedo = computed(() => history.pointer < history.stack.length - 1);

  // 只序列化策略编辑相关字段，确保撤销快照不会包含界面临时状态。
  const createHistorySnapshot = () =>
    JSON.stringify({
      actions: strategyActions.value,
      preActions: preActions.value,
      configItems: configItems.value,
      info: {
        name: strategyInfo.name,
        author: strategyInfo.author,
        description: strategyInfo.description,
        documentExtras: documentExtras.value,
        infoExtras: infoExtras.value,
      },
    });

  // 追加快照并丢弃当前指针之后的重做分支。
  const pushHistorySnapshot = () => {
    if (history.suspend) return;
    const snapshot = createHistorySnapshot();
    if (history.stack[history.pointer] === snapshot) return;
    history.stack = history.stack.slice(0, history.pointer + 1);
    history.stack.push(snapshot);
    if (history.stack.length > HISTORY_LIMIT) history.stack.shift();
    history.pointer = history.stack.length - 1;
  };

  // 恢复快照时暂时停用监听，避免一次恢复生成额外历史记录。
  const restoreHistorySnapshot = (snapshot) => {
    history.suspend = true;
    try {
      const data = JSON.parse(snapshot);
      strategyActions.value = data.actions ?? [];
      preActions.value = data.preActions ?? [];
      configItems.value = data.configItems ?? [];
      strategyInfo.name = data.info?.name ?? "";
      strategyInfo.author = data.info?.author ?? "";
      strategyInfo.description = data.info?.description ?? "";
      documentExtras.value = data.info?.documentExtras ?? {};
      infoExtras.value = data.info?.infoExtras ?? {};
      if (!strategyActions.value.some((item) => item.id === selectedActionId.value)) {
        selectedActionId.value = strategyActions.value[0]?.id ?? "";
      }
    } finally {
      nextTick(() => {
        history.suspend = false;
      });
    }
  };

  // 回退到上一个策略快照。
  const undoHistory = () => {
    if (!canUndo.value) return;
    history.pointer -= 1;
    restoreHistorySnapshot(history.stack[history.pointer]);
  };

  // 前进到下一个策略快照。
  const redoHistory = () => {
    if (!canRedo.value) return;
    history.pointer += 1;
    restoreHistorySnapshot(history.stack[history.pointer]);
  };

  // 输入类修改使用 400ms 防抖合并，保持原编辑体验。
  const stopHistoryWatch = watch(
    [strategyActions, preActions, configItems, () => strategyInfo.name, () => strategyInfo.author, () => strategyInfo.description],
    () => {
      if (history.suspend) return;
      clearTimeout(history.timer);
      history.timer = setTimeout(pushHistorySnapshot, 400);
    },
    { deep: true },
  );

  // 卸载时清除监听和定时器，避免组件销毁后继续写入历史栈。
  const disposeHistory = () => {
    stopHistoryWatch();
    clearTimeout(history.timer);
  };

  return {
    history,
    canUndo,
    canRedo,
    pushHistorySnapshot,
    restoreHistorySnapshot,
    undoHistory,
    redoHistory,
    disposeHistory,
  };
};
