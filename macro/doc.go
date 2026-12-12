// Package macro 提供 ABGI 桌面宏的录制、保存、导入导出和回放能力。
//
// 宏文件只保存声明式事件数据，不保存可执行脚本代码；回放时由 robotgo
// 按相对时间轴执行鼠标和键盘动作。包内 Service 负责保证同一时间只有一个
// 录制或回放任务运行，并提供 Esc / Ctrl+Alt+F12 急停能力。
package macro
