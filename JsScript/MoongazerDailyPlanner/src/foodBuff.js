// 按配置顺序保留唯一名称，忽略空白和连续分隔符。
export function parseFoodList(raw) {
    const names = String(raw ?? "").replace(/\s+/g, "").split(/[，,]/);
    return [...new Set(names.filter(Boolean))];
}

// 仅识别 1920×1080 背包右侧标题，避免说明文字中的同名词干扰判断。
function readFoodTitle() {
    if (typeof captureGameRegion !== "function" || typeof RecognitionObject === "undefined"
        || !RecognitionObject.ocrThis) {
        return "";
    }
    const screen = captureGameRegion();
    try {
        const title = screen.deriveCrop(1280, 100, 580, 85);
        try {
            // 标题可能被拆成多个文字块，合并后再比较。
            const blocks = title.findMulti(RecognitionObject.ocrThis);
            let text = "";
            for (let i = 0; i < blocks.count; i++) {
                text += blocks[i].text || "";
            }
            return text.replace(/\s+/g, "");
        } finally {
            title.dispose();
        }
    } finally {
        screen.dispose();
    }
}

// 同一次调度内每种食物单独计时，全部处于冷却时不操作界面。
export async function ensurePreCombatFoods(config, ct, foodState) {
    try {
        const now = Date.now();
        const pending = parseFoodList(config.preCombatFoods).filter(name =>
            !foodState.has(name) || now - foodState.get(name) > 280 * 1000);
        if (!pending.length || ct?.isCancellationRequested) {
            return;
        }

        // 一次打开背包，在食物页签处理全部待用名称。
        try {
            await genshin.returnMainUi();
            await sleep(800);
            keyPress("B");
            await sleep(1600);
            click(863, 51);
            await sleep(900);

            for (const foodName of pending) {
                if (ct?.isCancellationRequested) {
                    break;
                }
                // 重置上次筛选，输入名称并选中结果首格。
                click(170, 1020);
                await sleep(600);
                click(195, 1020);
                await sleep(600);
                click(110, 110);
                await sleep(500);
                inputText(foodName);
                await sleep(500);
                click(490, 1020);
                await sleep(800);
                click(180, 180);
                await sleep(700);

                // 有明确的不匹配证据时跳过，不写入冷却记录。
                const title = readFoodTitle();
                if (title && !title.includes(foodName)) {
                    log.warn("背包标题「{title}」与战前食物/药剂「{name}」不符，已跳过", title, foodName);
                    continue;
                }
                if (ct?.isCancellationRequested) {
                    break;
                }
                // 以点击使用后的时间作为防重复计时起点。
                click(1690, 1015);
                await sleep(800);
                foodState.set(foodName, Date.now());
                log.info("已使用战斗前食物/药剂：{name}", foodName);
            }
        } finally {
            // 取消或异常时也尝试退出背包，便于后续切队。
            await genshin.returnMainUi();
            await sleep(500);
        }
    } catch (error) {
        log.warn("战前食物/药剂处理异常，继续战斗流程：{reason}", String(error?.message || error));
    }
}
