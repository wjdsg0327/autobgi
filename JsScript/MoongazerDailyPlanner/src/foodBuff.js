// 解析中文或英文逗号分隔的食物名称，去除空白并按名称保序去重。
export function parseFoodList(raw) {
    if (raw === undefined || raw === null) return [];
    const seen = new Set();
    return String(raw).split(/[，,]/).map(name => name.replace(/\s+/g, "").trim()).filter(name => {
        if (!name || seen.has(name)) return false;
        seen.add(name);
        return true;
    });
}

// OCR 仅核对已选中物品的右侧详情标题；宿主未提供 OCR 时保留用户指定流程。
async function verifySelectedFood(foodName) {
    let screen = null;
    try {
        screen = captureGameRegion();
        const titleOcr = RecognitionObject.ocr(1430, 125, 420, 90);
        const result = screen.find(titleOcr);
        if (!result || !result.isExist()) return { available: true, text: "" };
        return { available: true, text: String(result.text || "") };
    } catch (error) {
        // 缺少旧版本 OCR API 或识别异常时按宿主无 OCR 处理，不中断战斗。
        return { available: false, text: "", error };
    } finally {
        if (screen) screen.dispose();
    }
}

// 在一次背包会话中逐项筛选食物；任何异常只记录警告，避免影响后续战斗任务。
export async function ensurePreCombatFoods(config, ct, foodState) {
    let openedInventory = false;
    try {
        const foodNames = parseFoodList(config && config.preCombatFoods);
        const now = Date.now();
        const pendingFoods = foodNames.filter(name => !foodState.has(name) || now - foodState.get(name) > 280 * 1000);
        if (pendingFoods.length === 0) return;

        openedInventory = true;
        await genshin.returnMainUi();
        await sleep(800);
        keyPress("B");
        await sleep(1600);
        click(863, 51);
        await sleep(900);

        for (const foodName of pendingFoods) {
            // 每项操作前检查取消请求，避免停止脚本后继续点击背包。
            if (ct && ct.isCancellationRequested) break;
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

            const verification = await verifySelectedFood(foodName);
            const normalizedTitle = verification.text.replace(/\s+/g, "");
            if (verification.available && normalizedTitle && !normalizedTitle.includes(foodName.replace(/\s+/g, ""))) {
                log.warn("食物筛选结果与名称不符，跳过使用：{name}；识别标题：{title}", foodName, verification.text);
                continue;
            }
            click(1690, 1015);
            await sleep(800);
            foodState.set(foodName, Date.now());
            log.info("已使用战斗前食物/药剂：{name}", foodName);
        }
    } catch (error) {
        log.warn("战斗前食物/药剂处理失败，将继续战斗：{reason}", String(error && error.message || error));
    } finally {
        if (openedInventory) {
            try {
                await genshin.returnMainUi();
                await sleep(500);
            } catch (error) {
                log.warn("关闭背包并返回主界面失败：{reason}", String(error && error.message || error));
            }
        }
    }
}
