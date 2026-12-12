// 入口保持精简，只等待每日规划完成并记录未处理异常。
import { runDailyPlanner } from "./src/taskRunner.js";

runDailyPlanner().catch(error => {
    log.error("望月每日规划入口异常：{message}", String(error && error.message || error));
});
